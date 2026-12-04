# Design

The users use case owns local subscriber rules and persistence. The panel service caches a typed operation set per target. Shared calls reuse the HTTP adapter. 3.1.x composes individual requests for batch operations. Later releases use synchronous bulk APIs. Failed writes never trigger an alternative mutation. The [compatibility matrix](../../../../docs/subgen.md#panel-api-compatibility) lists the routes, minimum versions, and upstream evidence.
