# Agent Matrix

| Role | Model | Responsibility |
| --- | --- | --- |
| Planner / Final Evaluator | `gpt-6.2-astra` | Scope, contract, integration and final evidence review |
| Contract Reviewer | `gpt-6.2-astra` | Independent contract review before implementation |
| Developer | `gpt-6.2-sol` | Implement only approved task allowlist |
| QA | `gpt-6.2-sol` | Independent acceptance, separate from Developer |

Developer and QA must be independently dispatched. If the model assigned to a role is unavailable, report BLOCKED; no silent model substitution. Protect unrelated dirty work and use an isolated worktree. Contract review and final acceptance are separate gates. No push/deployment without user authorization.
