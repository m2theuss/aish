# Local patches to gioui.org v0.9.0

- `app/internal/xkb/xkb_unix.go`: `DispatchKey` feeds the xkb compose state only on key press. Upstream also feeds
  key releases, so a dead key (for example acute then `e`) cancelled itself and accents only worked when both keys
  were held at the same time on X11 and Wayland.
