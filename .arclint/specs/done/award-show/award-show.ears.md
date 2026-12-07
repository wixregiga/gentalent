# award-show: requirements

Each line names the domain key it refers to. The rule text lives only in the domain recording.

- When an AwardShow runs in a Group, GenTalent shall organize certified Persons into a single-elimination bracket of FaceOff matchups without revoking any loser's certification. Domain: nominations / Group / entity / AwardShow
- When a FaceOff runs inside an AwardShow, GenTalent shall present two Persons head-to-head and collect Group Member votes until the FaceOff decides. Domain: nominations / Group / entity / FaceOff
- While an AwardShow is active in a Group, GenTalent shall refuse starting another AwardShow until the active one finishes or is cancelled. Domain: nominations / Group / invariant / one-active-award-show-per-group
- While an AwardShow is active, GenTalent shall keep at most one FaceOff open at a time. Domain: nominations / Group / invariant / one-open-face-off-per-award-show
- When a Group completes a monthly or yearly AwardShow for a calendar period, GenTalent shall forbid completing another AwardShow for that same period. Domain: nominations / Group / invariant / one-completed-award-show-per-period
- When a Group configures its FaceOff voting window, GenTalent shall require the window to be at least one hour. Domain: nominations / Group / invariant / face-off-window-at-least-one-hour
- When starting an AwardShow, GenTalent shall require at least two distinct eligible Persons in its pool. Domain: nominations / Group / assertion / award-show-needs-at-least-two-entrants
- When starting an AwardShow, GenTalent shall enter only certified Persons from the requested pool. Domain: nominations / Group / assertion / award-show-enters-only-certified-persons
- When starting a yearly AwardShow, GenTalent shall draw entrants only from that year's completed monthly AwardShow champions. Domain: nominations / Group / assertion / yearly-award-show-enters-monthly-champions
- When a Member sends an on-demand `!gtawards` start command, GenTalent shall allow only the Group's creator to start the AwardShow. Domain: nominations / Group / assertion / on-demand-award-show-started-only-by-creator
- When a Member sends `!gtawards cancel`, GenTalent shall allow only the Group's creator to cancel the active AwardShow. Domain: nominations / Group / assertion / award-show-cancelled-only-by-creator
- When randomized pacing is configured, GenTalent shall open a waiting FaceOff automatically only once its scheduled time arrives (unless summoned early). Domain: nominations / Group / assertion / scheduled-face-off-opens-when-due
- While a FaceOff is open, GenTalent shall let Members cast, change, or clear their vote until the FaceOff closes. Domain: nominations / Group / assertion / face-off-votes-change-until-close
- When a Member removes their choice reaction from a FaceOff message, GenTalent shall clear only the vote cast by that reaction. Domain: nominations / Group / assertion / removed-face-off-reaction-clears-only-its-vote
- When all Members have voted on a FaceOff for one minute or when the Group's FaceOff window expires, GenTalent shall close the FaceOff. Domain: nominations / Group / assertion / face-off-closed-when-due
- When a FaceOff closes with different vote totals, GenTalent shall advance the Person with more votes. Domain: nominations / Group / assertion / face-off-decided-by-majority
- When a FaceOff expires tied under creator tiebreak and the creator voted, GenTalent shall decide the winner by the creator's vote. Domain: nominations / Group / assertion / creator-vote-breaks-face-off-tie
- When an AwardShow crowns a Champion, GenTalent shall create the Champion celebration media at most once for that AwardShow. Domain: nominations / Group / assertion / champion-media-created-at-most-once-per-award-show
