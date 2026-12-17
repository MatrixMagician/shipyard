# Error budget policy

This policy applies to linkly and its two SLOs. The definitions live in
[`linkly.sloth.yaml`](../deploy/charts/linkly/slo/linkly.sloth.yaml).

| SLO | Objective | Budget over 30 days |
|---|---|---|
| `requests-availability` | 99.9% of requests are not 5xx | 0.1% of requests |
| `redirect-latency` | 99% of redirects finish in 250ms | 1% of redirects |

The window is a rolling 30 days. Budget spent is the share of the allowed bad
events already used in that window: `1 - slo:period_error_budget_remaining:ratio`
in Prometheus. Each SLO has its own budget and its own state below.

## States

| Budget spent | State | What happens |
|---|---|---|
| under 50% | Normal | Ship as usual. |
| 50% or more | Caution | Reliability work is first in the queue. Risky changes need a rollback plan in the PR. Review the causes at the next weekly check. |
| 100% | Exhausted | Feature freeze for linkly until the budget recovers above 0%. |

### Caution

- The owner of the on-call rotation lists the incidents and slow burns that spent
  the budget and opens issues for the causes.
- Changes to the chart, the app or the database must say how to revert them.
- Reliability issues move ahead of feature work. Features that were already in
  review may still merge.

### Exhausted

- Only these changes merge: fixes for the cause of the burn, reliability
  improvements, security fixes, and changes needed to restore the SLO.
- Releases that add features, schema changes or dependency upgrades wait.
- The freeze ends when the 30-day budget is back above 0%. Because the window is
  rolling, this happens as old bad events age out, not on a date.
- Nothing else about operations changes. Alerts, on-call and incident response
  work as usual.

## Who decides

The service owner decides the state. Anyone can propose a state change by citing
the budget query. The owner declares and lifts a freeze in the repository, in an
issue named `Error budget freeze: linkly`, so the history is public.

While the project has one maintainer, the maintainer is the owner and the
approver of exceptions.

## Exceptions

A freeze can be lifted early for a change that is not a reliability risk or that
reduces risk. The owner writes the reason in the freeze issue before merging.

Some bad events do not count against the budget by decision, not by rule:

- A load test or game day run on purpose, announced beforehand.
- An outage whose cause is outside linkly and the platform, such as a cloud
  provider incident. Record it in the freeze issue. The SLI keeps counting it,
  so the budget display stays honest, and the owner decides whether to freeze.

## Known limits of the SLIs

Both SLIs are measured inside the application. When the database is down,
readiness removes every pod from the Service, Traefik answers 503, and linkly
records nothing. That outage does not spend budget in the SLO, even though users
see errors. `LinklyNoAvailableReplicas` pages for it. The owner counts such
downtime against the budget by hand when deciding the state. An SLI measured at
the ingress, which closes this gap, comes with the cloud phases.

## Review

The owner reviews this policy after any incident that spent more than 50% of a
budget, and at least once per quarter.
