Feature: award-show

  @nominations_Group_AwardShow
  Scenario: AwardShow runs a bracket without revoking losers' certification
    Given Ada Lovelace, Grace Hopper, and Alan Turing are certified Generational Talents
    When a monthly AwardShow completes and crowns Ada Lovelace
    Then Grace Hopper and Alan Turing remain certified Generational Talents

  @nominations_Group_FaceOff
  Scenario: Non-power-of-two entrants receive first-round byes in the bracket
    Given 3 certified Persons enter an AwardShow
    When the AwardShow runs to completion
    Then 2 head-to-head FaceOffs decide the Champion

  @nominations_Group_one-active-award-show-per-group
  Scenario: Only one AwardShow is active per Group
    Given an AwardShow is currently active
    When the creator attempts to start another AwardShow
    Then the start is refused while the active AwardShow runs

  @nominations_Group_one-open-face-off-per-award-show
  Scenario: Only one FaceOff is open per AwardShow
    Given FaceOff 1 of an active AwardShow is open
    When a Member tries to summon the next FaceOff early
    Then the command refuses until FaceOff 1 closes

  @nominations_Group_one-completed-award-show-per-period
  Scenario: Completed monthly and yearly periods cannot be completed twice
    Given a monthly AwardShow for 2026-11 has completed
    When the creator tries to start another 2026-11 monthly AwardShow
    Then the start is refused, whereas a cancelled period may be re-run

  @nominations_Group_face-off-window-at-least-one-hour
  Scenario: FaceOff window below one hour is rejected
    Given a Group is constructed with a FaceOff window of 30 minutes
    Then Group creation fails with a FaceOff window error

  @nominations_Group_award-show-needs-at-least-two-entrants
  Scenario: An AwardShow requires at least two entrants
    Given only 1 certified Person exists in the 2026-11 pool
    When an AwardShow starts for 2026-11
    Then the start is refused

  @nominations_Group_award-show-enters-only-certified-persons
  Scenario: Rejected or open nominees never enter an AwardShow
    Given Ada Lovelace is certified and Alan Turing is rejected in 2026-11
    When a monthly AwardShow starts for 2026-11
    Then Alan Turing is excluded from the AwardShow entrants

  @nominations_Group_yearly-award-show-enters-monthly-champions
  Scenario: Yearly AwardShow draws only from that year's monthly champions
    Given 2026-10 champion is Ada Lovelace, 2026-11 champion is Grace Hopper, and Alan Turing was certified without winning a month
    When a 2026 yearly AwardShow starts
    Then only Ada Lovelace and Grace Hopper enter

  @nominations_Group_on-demand-award-show-started-only-by-creator
  Scenario: Non-creator cannot start an on-demand AwardShow
    Given Grace is a Member who is not the Group creator
    When Grace runs "!gtawards all"
    Then the start is refused

  @nominations_Group_award-show-cancelled-only-by-creator
  Scenario: Non-creator cannot cancel an active AwardShow
    Given an AwardShow is active and Grace is not the Group creator
    When Grace runs "!gtawards cancel"
    Then the cancellation is refused

  @nominations_Group_scheduled-face-off-opens-when-due
  Scenario: Randomly paced FaceOff stays waiting until due time or summon
    Given an AwardShow uses random pacing and FaceOff 2 is scheduled for tomorrow
    When time checks run today
    Then FaceOff 2 remains waiting until tomorrow arrives or a Member runs "!gtawards next"

  @nominations_Group_face-off-votes-change-until-close
  Scenario: Members can vote, switch, and clear until the FaceOff closes
    Given FaceOff 1 is open
    When Ada votes for contestant 1, switches to contestant 2, and clears her vote
    Then each change succeeds until FaceOff 1 closes

  @nominations_Group_removed-face-off-reaction-clears-only-its-vote
  Scenario: Removing a FaceOff reaction clears only the vote it cast
    Given Ada voted for contestant 1 via text and Grace voted via reaction
    When Grace removes her reaction and Ada adds then removes a reaction
    Then Grace's vote clears while Ada's text vote remains

  @nominations_Group_face-off-closed-when-due
  Scenario: FaceOff closes 1 minute after all votes or when the window expires
    Given FaceOff 1 is open with a 24 hour window
    When every Member votes and 1 minute passes
    Then FaceOff 1 closes

  @nominations_Group_face-off-decided-by-majority
  Scenario: More votes win a FaceOff
    Given Ada and Grace vote for contestant 1 and Alan votes for contestant 2
    When FaceOff 1 closes
    Then contestant 1 wins

  @nominations_Group_creator-vote-breaks-face-off-tie
  Scenario: Creator vote breaks a tied FaceOff under creator tiebreak
    Given Ada is the Group creator and votes for contestant 2 while Grace votes for contestant 1
    When FaceOff 1 expires in a 1-1 tie
    Then contestant 2 wins by creator tiebreak

  @nominations_Group_champion-media-created-at-most-once-per-award-show
  Scenario: Champion media is claimed at most once per AwardShow
    Given AwardShow 1 has completed with Champion Ada Lovelace
    When ClaimChampionMedia runs twice
    Then only the first claim returns the job
