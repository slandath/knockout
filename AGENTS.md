# Knockout Agent Notes

## Agent Routing

- Coordinator plans, workers execute: fan bulk/subagent work to Ember (`muse-ember-1.0`, low effort), keep coordination on Spark High.
- Escalate only on complexity: multi-file, ambiguous spec, or failing tests go to Spark High, then Wonder for architecture/hard debug.
- Never use Wonder for renames, single-file edits, or triage.
