# testmeta

The analyzer checks reporting metadata on Go tests and their subtests.

## Language

**Scenario**: A test or subtest with its own name and metadata. A scenario is a group or a leaf.

**Group**: A scenario that registers subtests. Its metadata, except the title, is available to its children.

**Leaf**: A scenario with no subtests. Required and recommended attributes are checked here.

**Category**: The kind of scenario, such as a successful operation, an expected rejection, a value near a limit or another unusual case.

**Layer**: The scope of a test, from a single unit to an end-to-end flow.

**Type**: The property a test verifies, such as functionality, performance, security or reliability.

**Tag**: A free-form label for selecting related scenarios. A scenario may have several tags.

**Finding**: A rule violation or warning at a source location. Repeated identical findings at that location count once.
