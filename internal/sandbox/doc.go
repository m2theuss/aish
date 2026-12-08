// Package sandbox isolates local AI CLI processes per OS (Linux bubblewrap,
// Windows Job Object and filesystem ACL/integrity restrictions) with explicit
// fallback warnings when isolation layers are unavailable.
package sandbox
