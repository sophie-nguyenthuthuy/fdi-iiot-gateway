<!--
Thanks for the contribution. Pick the component(s) and check the boxes.
-->

## Summary

<!-- One sentence. Why is this change needed? -->

## Component(s)

- [ ] edge gateway
- [ ] ingestion service
- [ ] api service
- [ ] fleet service
- [ ] web dashboard
- [ ] deploy / helm / terraform
- [ ] docs

## Risk

- [ ] Touches code that runs in customer factories (`edge/`)
- [ ] Touches data path (`services/ingestion/`, migrations)
- [ ] Touches auth / multi-tenancy (`services/api/internal/auth`, RLS)
- [ ] Touches secrets handling or OTA

If any box above is checked, please tag `@fdi-iiot/security` for review.

## Testing

- [ ] Unit tests added/updated
- [ ] Integration test against the dev stack passes (`make dev-up && make ci`)
- [ ] Manual verification — describe what you ran below

```
<!-- paste curl / dashboard screenshots / logs here -->
```

## Rollback

How to revert in production if this goes wrong?
