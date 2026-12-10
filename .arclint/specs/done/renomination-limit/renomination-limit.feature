Feature: renomination-limit

  @nominations_Group_renomination-limit-within-range
  Scenario: Out-of-range renomination limits are refused
    Given a Group configures a renomination limit of 0 or 4
    When the Group is loaded
    Then startup fails naming renomination_limit

  @nominations_Group_renominated-within-renomination-limit
  Scenario: A Person cannot be renominated once their renominations reach the Group limit
    Given a Group allows renomination with a limit of 2
    And a Person was rejected initially and rejected on 1 renomination
    When the Group lowers its renomination limit to 1
    And a Member attempts to renominate that Person
    Then the renomination is refused

  @nominations_Group_banned-person-never-renominated
  Scenario: A banned Person cannot be renominated even if the limit is raised later
    Given a Group allows renomination with a limit of 1
    And a Person's renomination was finalized as rejected and permanently banned them
    When the Group raises its renomination limit to 3
    And a Member attempts to renominate that Person
    Then the renomination is refused

  @nominations_Group_final-rejection-bans-renomination
  Scenario: Rejecting a Person's final allowed renomination permanently bans them
    Given a Group allows renomination with a limit of 1
    And a Person was rejected initially and has an open renomination
    When that renomination is finalized as rejected
    Then the Person is permanently banned from renomination
