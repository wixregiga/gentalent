# space-delimited-voting: requirements

Each line names the domain key it refers to. The rule text lives only in the domain recording.

- **R1** When a Member sends a vote (`!Y`, `!N`, `!C`, or `!!` variants) or `!final` with horizontal space- or tab-delimited Nomination numbers and tight-hyphen ranges (`!Y 28 34-36 39`, `!final 28 34-36`), GenTalent shall resolve every named Nomination through one canonical parser and apply all-or-none, while `!gtshame` and `!gtsame` remain single-reference per slot.
  Domain: nominations / Group / assertion / vote-names-its-nomination
- **R2** When a numeric list in a vote or `!final` encounters punctuation (`.` `,` `!` `?` `;` `:`), a spaced dash (` - `), a newline, or a non-numeric token (`10/10`, `100%`, `2nd`, `1990s`, words), GenTalent shall end the numeric list and ignore trailing banter, while still chaining subsequent vote commands in the same message (`!Y 28 34 !N 39`).
  Domain: nominations / Group / assertion / vote-names-its-nomination
- **R3** When a numeric list contains a malformed numeric/range token (`0`, reversed range `36-34`, overflow) or expands to more than 50 Nominations in one clause, GenTalent shall refuse the entire message and record nothing.
  Domain: nominations / Group / assertion / vote-names-its-nomination
- **R4** When a vote or `!final` parses a space-delimited multi-number list, stops at punctuation immediately before another number, or is refused on a second-or-later number in a multi-number list, delivery shall return typed privacy-safe notices that composition logs via `internal/shared/logging` (silent in chat).
  Domain: nominations / Group / assertion / vote-names-its-nomination
- **R5** When `who_nominate_delay_seconds` is omitted from configuration, GenTalent shall default it to 5 seconds.
  Domain: nominations / Group / invariant / who-nominate-delay-not-negative
