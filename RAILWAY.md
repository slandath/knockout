# Railway deployment

One image, one web service, one Postgres plugin. The `Dockerfile` in this
repo builds the Go binary and the CSS, then serves with `entrypoint.sh`,
which runs `./app migrate --force` first (migrations hold a database lock,
so concurrent runs are safe).

| Service  | Start command   | Purpose                                    |
| -------- | --------------- | ------------------------------------------ |
| web      | `./entrypoint.sh` | Serves the app. Health check path `/up`. |

Create the web service from this repo, add a Postgres plugin, and set:

| Variable          | Value                                              |
| ----------------- | -------------------------------------------------- |
| `APP_ENV`         | `production`                                       |
| `APP_DEBUG`       | `false`                                            |
| `APP_KEY`         | Output of `./app key:generate --show`, unique per environment |
| `APP_URL`         | The web service's public URL                       |
| `DATABASE_URL`    | Provided by the Postgres plugin                    |
| `PORT`            | Provided by Railway; the entrypoint maps it to `SERVER_PORT` |
| `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` | GitHub OAuth app creds |

Register `APP_URL/auth/github/callback` as the OAuth app's callback URL.

After the first deploy, seed the demo tournament and create the admin:

```sh
./app db:seed
```

Then set the admin flag on your user row directly in Postgres
(the login links your GitHub account to the matching email on first
sign-in):

```sql
UPDATE users SET role = 'admin' WHERE email = 'you@example.com';
```

`APP_URL` must match the public host: page routes reject other hosts with
a 400, while `/up` answers regardless, so keep the health check on `/up`.
