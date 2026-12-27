# The demo is a second instance beside production

The public demo runs at `demo.dandori.simopzz.com` as a second instance of production's image on production's server: a Compose project of its own (`deploy/demo/compose.yaml`) with the app in demo mode (ADR-0025) and a throwaway Postgres. Anyone can use it without an invite, so it is kept out of the process and the database that hold real Users' data, and what it can take from the server is capped.

- **No way to production.** Its environment holds no database URL, Supabase key or Claude key of production's, only a Grafana token of its own, which can be revoked alone. Production's Caddy serves its host over a network that production's app isn't on.
- **Production goes first.** The app and Postgres get a quarter of a vCPU and 256 MB each, and a smaller CPU share than production's containers. Caddy refuses a request body over 64 KB on its host.
- **Nothing is kept.** The demo wipes its database each time it starts, then plays the story again: a deploy replaces only the app's container, so Postgres having no volume isn't enough. Each minute it measures the database, and past 1 GB it stops for Compose to start it again. It refuses to wipe a database whose tables aren't a demo's.
- **Every merge that deploys production deploys it**, after production and with the same image. A demo that fails turns the job red, with production already deployed.

## Considered Options

- **Inside the production app**: an anonymous sign-in, a model chosen per User, a way to write weeks of history and a cleanup of Visitors' rows, all new code, and a mistake or an overload in the demo would reach real Users.
- **A schema in production's Supabase database**: the demo would hold credentials to the database with real Users' data, and share its connections.
- **A Supabase project of its own**: the demo signs Visitors in with the fake Auth, so it would only be a remote Postgres, with credentials to manage and wiping to script.
- **A clock that follows the real date**: the story would be played up to today again and again, and what a Visitor finds would depend on the hour.

## Consequences

- A deploy, a restart or a full database ends every visit under way. The demo is away for the minutes the story takes to play on a quarter of a vCPU, which its pages say, and the deploy waits up to 10 of them.
- There is nothing to back up or migrate.
- The CPU and memory caps and the 30 kitchens are confirmed by a load test on the server (#719). With almost every kitchen reading and planning at once, and 520 requests a second on the entry page, production's signed-out pages stayed as fast as with no load. The demo's own pages took 1 to 3 seconds, slowed by the app's quarter of a vCPU. Memory peaked at 65 MB in the app and 179 MB in Postgres.
- Production's Compose project makes the network the two share, so production starts without the demo, and the demo can't start until production's project has made it.
