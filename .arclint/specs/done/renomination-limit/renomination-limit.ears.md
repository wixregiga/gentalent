# renomination-limit: requirements

Each line names the domain key it refers to. The rule text lives only in the domain recording.

- When a Group is configured, GenTalent shall require its renomination limit to fall within the allowed range. Domain: nominations / Group / invariant / renomination-limit-within-range
- When a Member renominates a rejected Person, GenTalent shall allow the renomination only while the Person's non-merged renominations are below the Group's renomination limit. Domain: nominations / Group / assertion / renominated-within-renomination-limit
- When a Member renominates a Person, GenTalent shall refuse any Person who is permanently banned from renomination. Domain: nominations / Group / assertion / banned-person-never-renominated
- When a Person's final allowed renomination is finalized as rejected, GenTalent shall permanently ban that Person from renomination. Domain: nominations / Group / assertion / final-rejection-bans-renomination
