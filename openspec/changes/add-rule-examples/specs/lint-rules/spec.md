# Spec Delta

## ADDED Requirements

### Requirement: Rule examples documentation
Every rule in the registry SHALL carry a complete example record consisting of
four non-empty parts: a vulnerable code snippet, the diagnostic text the rule
reports on that snippet, a fixed code snippet, and false-positive notes. The
generated rule documentation SHALL render, for every rule, one example section
containing all four parts, and SHALL fail validation or the docs test when the
examples are missing or the rendered file is out of date with the registry.

#### Scenario: A rule without an example fails validation
- **WHEN** the rule catalog is validated and a rule has an empty or incomplete example record
- **THEN** the validation fails naming that rule

#### Scenario: Example sections are rendered
- **WHEN** the rule documentation is generated from the registry
- **THEN** every rule has an example section with the vulnerable snippet, the diagnostic text, the fixed snippet, and the false-positive notes

#### Scenario: Docs stay in sync with the registry
- **WHEN** the rule catalog changes and the generated documentation file is not regenerated
- **THEN** the documentation test fails and names the regeneration command
