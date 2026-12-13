# temporary-member-mute: requirements

Each line names the domain key it refers to. The rule text lives only in the domain recording.

- When a Member is marked AFK or loaded into a Group, GenTalent shall maintain the active-member floor. Domain: nominations / Group / invariant / at-least-two-active-members
- When marking a Member AFK, GenTalent shall enforce who may mark that Member AFK. Domain: nominations / Group / assertion / afk-marked-only-by-self-or-creator
- When marking a Member back from AFK, GenTalent shall enforce who may mark that Member back. Domain: nominations / Group / assertion / back-marked-only-by-self-or-creator
- When an AFK Member casts a vote or nominates, GenTalent shall mark them back from AFK. Domain: nominations / Group / assertion / vote-returns-afk-member
- When a Member nominates, GenTalent shall check the Group open nomination limit using active-waiting Nominations. Domain: nominations / Group / assertion / open-nominations-within-group-limit
- When a Member nominates, GenTalent shall check the Member open nomination limit using active-waiting Nominations. Domain: nominations / Group / assertion / open-nominations-within-member-limit
- When a Member casts an unnamed vote with multiple Nominations open, GenTalent shall route or require a number according to active-waiting Nominations. Domain: nominations / Group / assertion / vote-names-its-nomination
- When evaluating an open FaceOff to close, GenTalent shall apply unanimous votes, clinched AFK majorities, or window expiry. Domain: nominations / Group / assertion / face-off-closed-when-due
