# Local patches to github.com/charmbracelet/x/vt v0.1.2

- `scrollback.go`: `Scrollback.Pushed()` returns the total number of lines pushed, including the ones the ring buffer
  already dropped. aish uses the difference to keep the reading position anchored when the history is full. Test files
  were removed from this copy.
- `utf8.go`: a Dingbats symbol followed by VS16 (e.g. U+276F) stays one cell wide, as in ConPTY.
- `emulator.go`: a UTF-8 character containing byte 0x9C (e.g. U+2733) inside an OSC/DCS/APC string no longer ends the string as a C1 ST.
