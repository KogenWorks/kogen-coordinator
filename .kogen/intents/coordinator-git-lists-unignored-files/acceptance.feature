Feature: List unignored files from git.Repo

  Scenario: List tracked and untracked files while excluding ignored files
    Given coordinator-git-lists-unignored-files: a temporary Git repository
    And coordinator-git-lists-unignored-files: the repository contains a tracked file "tracked.txt"
    And coordinator-git-lists-unignored-files: the repository contains an untracked file "untracked.txt"
    And coordinator-git-lists-unignored-files: the repository ignores "ignored.txt" in ".gitignore"
    And coordinator-git-lists-unignored-files: the repository contains an untracked file "ignored.txt"
    Then coordinator-git-lists-unignored-files: Unignored succeeds with paths
      """
      [".gitignore", "tracked.txt", "untracked.txt"]
      """

  Scenario: Preserve paths containing a space or a newline
    Given coordinator-git-lists-unignored-files: a temporary Git repository
    And coordinator-git-lists-unignored-files: the repository contains a tracked file "dir/with space.txt"
    And coordinator-git-lists-unignored-files: the repository contains an untracked file with a newline between "line one" and "line two.txt"
    Then coordinator-git-lists-unignored-files: Unignored succeeds with paths
      """
      ["dir/with space.txt", "line one\nline two.txt"]
      """

  Scenario: Return no paths and no error in an empty repository
    Given coordinator-git-lists-unignored-files: a temporary Git repository
    Then coordinator-git-lists-unignored-files: Unignored succeeds with paths
      """
      []
      """

  Scenario: Return an error when Git fails
    Given coordinator-git-lists-unignored-files: a temporary directory outside any Git repository
    Then coordinator-git-lists-unignored-files: Unignored returns an error
