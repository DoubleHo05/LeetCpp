# PA05 load runner

This runner sends one C++ solution from each of 80 distinct student accounts to an open `class-a` lab. First attempts are spaced by 0.1 seconds, so the client sends all 80 within 7.9 seconds. It polls until results arrive or the 890-second deadline expires. It reuses each student's idempotency key on a retry.

Create a lab from `lab.json` as the class A TA. Configure the API's `LOAD_STUDENT_TOKENS` with a JSON array of 80 distinct test tokens, then deploy the API. Keep the same array in a local `.env.pa5-load` file with the API origin and new lab ID:

```dotenv
BASE_URL=https://<api-host>
LOAD_LAB_ID=<lab-uuid>
LOAD_STUDENT_TOKENS=["<token-01>","<token-02>","...<80 total>"]
```

Keep the token file outside Git. Start the trusted worker and its sandbox before the run. From the repository root:

```sh
docker build -t leetkob-pa5-load ./load
docker run --rm --env-file .env.pa5-load leetkob-pa5-load > /tmp/pa5-load-result.json
```

The JSON reports client-observed acceptance, final results, errors, duplicates and latency. It cannot measure actual model calls or cost; join its submission IDs with server telemetry for those values. Keep every failed attempt in the run report. A successful client summary alone does not prove server arrival timing or model use.
