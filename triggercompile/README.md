# Shared triggers

A trigger is a declarative condition on an event, independent of the execution target. Foundation Kit owns the event envelope, predicates, field mapping, scoped deduplication, timer syntax and durable admission journal. This package compiles the Starlark form of that language; data-services collectors use it in `source(triggers=[...])`. Hosts validate producer declarations and own execution, authorization and lifecycle.

Workflows declare no triggers: craggy-harness runs a workflow from a `core.trigger@1` contribution.

```python
source(
    name = "shared-libraries",
    triggers = [on_event("artifacts.created@1",
        where = ends_with("data.name", ".so"),
        input = {"subject": event_field("data.id")},
        deduplicate = ["data.id", "data.digest"])],
)
```

`eq`, `ends_with`, `exists`, `all_of`, `any_of` and `not_` build structured predicates; `event_field` selects an envelope or payload field. Literal input values are JSON. `manual=True` holds admissions for release; `replay=True` explicitly matches retained history. Without explicit deduplication, event publisher, scope and ID identify the occurrence. `every("5m")` and `cron("0 * * * *")` declare timers; cron is UTC and missed ticks coalesce.

A durable admission pins event and mapped input. An explicit retry creates a new attempt. This is not a guarantee of exactly-once external effects.

## Implementation status

Shared Starlark expressions and source constructors compile to Foundation Kit values. Runtime execution and authorization are host-owned.
