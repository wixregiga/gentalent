Feature: space-delimited-voting

  @nominations_Group_vote-names-its-nomination
  Scenario: Space-delimited numbers, mixed ranges, and chained commands with banter
    Given Nominations 1, 2, 3, 4, and 5 are open
    When a Member sends "!Y 1   2-3  !N 4 5. They're all generational to me"
    Then YES is recorded on Nominations 1, 2, and 3
    And NO is recorded on Nominations 4 and 5

  @nominations_Group_vote-names-its-nomination
  Scenario: Punctuation, spaced dash, newline, and non-numeric tokens end the numeric list
    Given Nominations 1, 2, and 3 are open
    When a Member sends "!Y 1, 2" or "!Y 1 - 2 out of 10" or "!Y 1 10/10" or "!Y 1\n2"
    Then only Nomination 1 is voted on
    And a typed comma-before-number notice is returned for "!Y 1, 2"

  @nominations_Group_vote-names-its-nomination
  Scenario: Malformed mid-list token or clause over 50 refs refuses the whole message
    Given Nominations 1 and 2 are open
    When a Member sends "!Y 1 3-2" or "!Y 1 0" or "!Y 1-30 31-60"
    Then the message is refused and no votes are recorded

  @nominations_Group_vote-names-its-nomination
  Scenario: Domain refusal on a second-or-later number refuses all-or-none and returns a notice
    Given Nomination 1 is open and Nomination 99 does not exist
    When a Member sends "!Y 1 99"
    Then the message is refused with no votes recorded on Nomination 1
    And a typed multi-number-refused notice is returned

  @nominations_Group_vote-names-its-nomination
  Scenario: Finalize supports space-delimited numbers and mixed ranges while shame and same stay single-ref
    Given Nominations 1, 2, 3, and 4 have all votes in by the same nominator
    When the nominator sends "!final 1 3-4"
    Then Nominations 1, 3, and 4 are finalized and Nomination 2 stays open
    And "!gtsame 1 2" continues to compare Nomination 1 and Nomination 2

  @nominations_Group_who-nominate-delay-not-negative
  Scenario: Default who_nominate_delay_seconds is 5 seconds
    Given a config file that omits who_nominate_delay_seconds
    When configuration is loaded
    Then who_nominate_delay_seconds defaults to 5
