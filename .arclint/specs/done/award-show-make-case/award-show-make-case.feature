Feature: award-show-make-case

  @nominations_Group_Case
  Scenario: An in-flight Case still completes after its FaceOff closes
    Given an AwardShow has an open FaceOff between Ada Lovelace and Grace Hopper
    And a Member requested a Case for that FaceOff which is currently creating
    When the FaceOff closes before AI finishes
    Then the Case still transitions to ready when AI returns

  @nominations_Group_face-off-case-only-when-group-allows
  Scenario: Requesting a FaceOff Case is refused when disabled for the Group
    Given the Group has FaceOff cases disabled
    And an AwardShow has an open FaceOff
    When a Member requests a FaceOff Case
    Then the request is refused

  @nominations_Group_face-off-case-only-while-open
  Scenario: Requesting a FaceOff Case requires an open FaceOff
    Given no FaceOff is currently open in the Group
    When a Member requests a FaceOff Case
    Then the request is refused

  @nominations_Group_face-off-case-made-at-most-once
  Scenario: A FaceOff gets at most one Case unless an earlier attempt failed or was interrupted
    Given an AwardShow has an open FaceOff
    When a Member requests a FaceOff Case
    And another Member requests a Case while the first is requested, creating, or ready
    Then the second request is refused
    When the first Case fails or is interrupted
    And a Member requests a FaceOff Case again while the FaceOff is open
    Then a new Case is created for that FaceOff
