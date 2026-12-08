# Local patches to github.com/charmbracelet/x/vt v0.1.2

- `scrollback.go`: `Scrollback.Pushed()` returns the total number of lines pushed, including the ones the ring buffer
  already dropped. aish uses the difference to keep the reading position anchored when the history is full. Test files
  were removed from this copy.
