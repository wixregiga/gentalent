Feature: temporary-member-mute

  @nominations_Group_at-least-two-active-members
  Scenario: A Group refuses marking a Member AFK when fewer than two active Members would remain
    Given a Group with three Members where one is already AFK
    When another Member attempts to go AFK
    Then the request is refused

  @nominations_Group_afk-marked-only-by-self-or-creator
  Scenario: Only the Member themselves or the Group creator can mark a Member AFK
    Given a three-Member Group
    When a non-creator Member attempts to mark another Member AFK
    Then the request is refused

  @nominations_Group_back-marked-only-by-self-or-creator
  Scenario: Only the Member themselves or the Group creator can mark a Member back from AFK
    Given a three-Member Group where one non-creator Member is AFK
    When another non-creator Member attempts to mark that Member back
    Then the request is refused

  @nominations_Group_vote-returns-afk-member
  Scenario: An AFK Member who votes or nominates is automatically marked back
    Given an AFK Member in a Group with an open Nomination
    When that Member votes on the Nomination
    Then the vote counts and the Member is no longer AFK

  @nominations_Group_open-nominations-within-group-limit
  Scenario: Open Nominations waiting only on AFK Members do not block new Nominations under the Group limit
    Given a Group with open nomination limit 1 and one AFK Member
    And all active Members have voted on the first open Nomination
    When an active Member nominates another Person
    Then the new Nomination opens

  @nominations_Group_open-nominations-within-member-limit
  Scenario: Open Nominations waiting only on AFK Members do not block new Nominations under the Member limit
    Given a Group with member open nomination limit 1 and one AFK Member
    And an active Member nominated the first Person and all active Members voted on it
    When that same active Member nominates another Person
    Then the new Nomination opens

  @nominations_Group_vote-names-its-nomination
  Scenario: An unnamed vote targets the single open Nomination still needing active votes
    Given a Group with an older Nomination waiting only on an AFK Member and a newer Nomination needing active votes
    When an active Member casts an unnamed vote
    Then the vote counts on the newer Nomination

  @nominations_Group_face-off-closed-when-due
  Scenario: An open FaceOff closes early only when active Members clinch a Group majority while a Member is AFK
    Given an AwardShow with an open FaceOff in a three-Member Group where one Member is AFK
    When both active Members vote for the same contestant
    Then the FaceOff closes one minute later
