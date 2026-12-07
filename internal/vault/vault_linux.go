//go:build linux

package vault

import (
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	secretServiceDest       = "org.freedesktop.secrets"
	secretServicePath       = dbus.ObjectPath("/org/freedesktop/secrets")
	defaultCollectionPath   = dbus.ObjectPath("/org/freedesktop/secrets/aliases/default")
	secretServiceIface      = "org.freedesktop.Secret.Service"
	secretCollectionIface   = "org.freedesktop.Secret.Collection"
	secretItemIface         = "org.freedesktop.Secret.Item"
	secretSessionIface      = "org.freedesktop.Secret.Session"
	secretPromptIface       = "org.freedesktop.Secret.Prompt"
	promptUnlockTimeout     = 30 * time.Second
)

// dbusSecret matches the D-Bus Secret struct (oayays) defined by org.freedesktop.secrets.
type dbusSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

type linuxSecretServiceBackend struct{}

func newPlatformBackend() rawBackend {
	return &linuxSecretServiceBackend{}
}

func (l *linuxSecretServiceBackend) writeRaw(ref string, blob []byte) error {
	conn, sessionPath, err := openSecretSession()
	if err != nil {
		return err
	}
	defer closeSecretSession(conn, sessionPath)

	if err := ensureUnlocked(conn, defaultCollectionPath); err != nil {
		return err
	}

	attrs := secretAttributes(ref)
	props := map[string]dbus.Variant{
		secretItemIface + ".Label":      dbus.MakeVariant("aish SSH credential (" + ref + ")"),
		secretItemIface + ".Attributes": dbus.MakeVariant(attrs),
	}
	sec := dbusSecret{
		Session:     sessionPath,
		Parameters:  []byte{},
		Value:       blob,
		ContentType: "application/octet-stream",
	}

	collObj := conn.Object(secretServiceDest, defaultCollectionPath)
	var itemPath dbus.ObjectPath
	var promptPath dbus.ObjectPath
	if err := collObj.Call(secretCollectionIface+".CreateItem", 0, props, sec, true).Store(&itemPath, &promptPath); err != nil {
		return fmt.Errorf("%w: SecretService CreateItem: %v", ErrVaultUnavailable, err)
	}
	if isActivePrompt(promptPath) {
		if err := runPrompt(conn, promptPath); err != nil {
			return err
		}
	}
	return nil
}

func (l *linuxSecretServiceBackend) readRaw(ref string) ([]byte, error) {
	conn, sessionPath, err := openSecretSession()
	if err != nil {
		return nil, err
	}
	defer closeSecretSession(conn, sessionPath)

	itemPath, locked, err := findSecretItem(conn, ref)
	if err != nil {
		return nil, err
	}
	if locked {
		if err := unlockObjects(conn, []dbus.ObjectPath{itemPath}); err != nil {
			return nil, err
		}
	}

	svcObj := conn.Object(secretServiceDest, secretServicePath)
	var secrets map[dbus.ObjectPath]dbusSecret
	if err := svcObj.Call(secretServiceIface+".GetSecrets", 0, []dbus.ObjectPath{itemPath}, sessionPath).Store(&secrets); err != nil {
		return nil, fmt.Errorf("%w: SecretService GetSecrets: %v", ErrVaultUnavailable, err)
	}
	sec, ok := secrets[itemPath]
	if !ok {
		return nil, ErrSecretNotFound
	}
	out := make([]byte, len(sec.Value))
	copy(out, sec.Value)
	clear(sec.Value)
	return out, nil
}

func (l *linuxSecretServiceBackend) deleteRaw(ref string) error {
	conn, sessionPath, err := openSecretSession()
	if err != nil {
		return err
	}
	defer closeSecretSession(conn, sessionPath)

	itemPath, locked, err := findSecretItem(conn, ref)
	if err != nil {
		return err
	}
	if locked {
		if err := unlockObjects(conn, []dbus.ObjectPath{itemPath}); err != nil {
			return err
		}
	}

	itemObj := conn.Object(secretServiceDest, itemPath)
	var promptPath dbus.ObjectPath
	if err := itemObj.Call(secretItemIface+".Delete", 0).Store(&promptPath); err != nil {
		return fmt.Errorf("%w: SecretService Delete: %v", ErrVaultUnavailable, err)
	}
	if isActivePrompt(promptPath) {
		if err := runPrompt(conn, promptPath); err != nil {
			return err
		}
	}
	return nil
}

func openSecretSession() (*dbus.Conn, dbus.ObjectPath, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, "", fmt.Errorf("%w: connect D-Bus session bus: %v", ErrVaultUnavailable, err)
	}

	svcObj := conn.Object(secretServiceDest, secretServicePath)
	var output dbus.Variant
	var sessionPath dbus.ObjectPath
	if err := svcObj.Call(secretServiceIface+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&output, &sessionPath); err != nil {
		_ = conn.Close()
		return nil, "", fmt.Errorf("%w: SecretService OpenSession: %v", ErrVaultUnavailable, err)
	}
	return conn, sessionPath, nil
}

func closeSecretSession(conn *dbus.Conn, sessionPath dbus.ObjectPath) {
	if conn == nil {
		return
	}
	if sessionPath != "" && sessionPath != "/" {
		_ = conn.Object(secretServiceDest, sessionPath).Call(secretSessionIface+".Close", 0).Err
	}
	_ = conn.Close()
}

func findSecretItem(conn *dbus.Conn, ref string) (dbus.ObjectPath, bool, error) {
	svcObj := conn.Object(secretServiceDest, secretServicePath)
	var unlocked []dbus.ObjectPath
	var locked []dbus.ObjectPath
	if err := svcObj.Call(secretServiceIface+".SearchItems", 0, secretAttributes(ref)).Store(&unlocked, &locked); err != nil {
		return "", false, fmt.Errorf("%w: SecretService SearchItems: %v", ErrVaultUnavailable, err)
	}
	if len(unlocked) > 0 {
		return unlocked[0], false, nil
	}
	if len(locked) > 0 {
		return locked[0], true, nil
	}
	return "", false, ErrSecretNotFound
}

func ensureUnlocked(conn *dbus.Conn, collection dbus.ObjectPath) error {
	collObj := conn.Object(secretServiceDest, collection)
	variant, err := collObj.GetProperty(secretCollectionIface + ".Locked")
	if err != nil {
		return fmt.Errorf("%w: query default collection Locked property: %v", ErrVaultUnavailable, err)
	}
	locked, ok := variant.Value().(bool)
	if !ok || !locked {
		return nil
	}
	return unlockObjects(conn, []dbus.ObjectPath{collection})
}

func unlockObjects(conn *dbus.Conn, paths []dbus.ObjectPath) error {
	svcObj := conn.Object(secretServiceDest, secretServicePath)
	var unlocked []dbus.ObjectPath
	var promptPath dbus.ObjectPath
	if err := svcObj.Call(secretServiceIface+".Unlock", 0, paths).Store(&unlocked, &promptPath); err != nil {
		return fmt.Errorf("%w: SecretService Unlock: %v", ErrVaultUnavailable, err)
	}
	if isActivePrompt(promptPath) {
		return runPrompt(conn, promptPath)
	}
	if len(unlocked) == 0 {
		return ErrVaultLocked
	}
	return nil
}

func runPrompt(conn *dbus.Conn, promptPath dbus.ObjectPath) error {
	sigCh := make(chan *dbus.Signal, 4)
	conn.Signal(sigCh)
	defer conn.RemoveSignal(sigCh)

	rule := fmt.Sprintf("type='signal',path='%s',interface='%s',member='Completed'", promptPath, secretPromptIface)
	if err := conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, rule).Err; err != nil {
		return fmt.Errorf("%w: subscribe prompt signal: %v", ErrVaultUnavailable, err)
	}
	defer func() {
		_ = conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, rule).Err
	}()

	promptObj := conn.Object(secretServiceDest, promptPath)
	if err := promptObj.Call(secretPromptIface+".Prompt", 0, "").Err; err != nil {
		return fmt.Errorf("%w: invoke SecretService Prompt: %v", ErrVaultUnavailable, err)
	}

	timer := time.NewTimer(promptUnlockTimeout)
	defer timer.Stop()

	for {
		select {
		case sig := <-sigCh:
			if sig == nil || sig.Path != promptPath || sig.Name != secretPromptIface+".Completed" {
				continue
			}
			if len(sig.Body) > 0 {
				if dismissed, ok := sig.Body[0].(bool); ok && dismissed {
					return ErrVaultLocked
				}
			}
			return nil
		case <-timer.C:
			return fmt.Errorf("%w: timed out waiting for unlock prompt", ErrVaultLocked)
		}
	}
}

func isActivePrompt(p dbus.ObjectPath) bool {
	return p != "" && p != "/"
}

func secretAttributes(ref string) map[string]string {
	return map[string]string{
		"application":    "aish",
		"credential_ref": ref,
	}
}
