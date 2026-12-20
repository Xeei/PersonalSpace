# The Dashboard is reachable only from localhost and has no authentication

The Dashboard is private to its single owner and is opened only on their Mac, so the Go server listens on `127.0.0.1` alone and has no login. Binding to localhost is what keeps it private: nothing outside the machine can reach it. We chose this over hosting it with authentication because it removes a whole layer (accounts, sessions, TLS, a public host) for the first version.

## Consequences

Opening the Dashboard from a phone or any other device is not possible under this decision. Supporting that later means hosting the server somewhere reachable and adding authentication, which supersedes this ADR.
