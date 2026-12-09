# award-show-make-case: requirements

Each line names the domain key it refers to. The rule text lives only in the domain recording.

- When a Member requests AI to make the case between two Persons, GenTalent shall record a Case with its own CaseNumber and track its lifecycle independently of any FaceOff that references it. Domain: nominations / Group / entity / Case
- When a Member requests a FaceOff Case, GenTalent shall allow the request only when the Group allows FaceOff cases. Domain: nominations / Group / assertion / face-off-case-only-when-group-allows
- When a Member requests a FaceOff Case, GenTalent shall allow the request only while a FaceOff is open. Domain: nominations / Group / assertion / face-off-case-only-while-open
- When a Member requests a FaceOff Case for an open FaceOff, GenTalent shall create at most one Case for that FaceOff unless an earlier attempt failed or was interrupted. Domain: nominations / Group / assertion / face-off-case-made-at-most-once
- When the nomination process asks AI to make the case between two Persons, the ai context shall produce concise comparative reasoning and prime-era portraits without depending on AwardShow or FaceOff concepts. Domain: ai / bounded_context / ai
