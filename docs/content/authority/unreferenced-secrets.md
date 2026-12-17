# Unreferenced passwords and keys

When you create an SSH asset, the authority stores its password or private key first and adds the asset after that. If adding the asset fails, for example because another asset of the project has the name, the value stays stored and no asset refers to it. Run `authority delete-unreferenced-secrets` regularly to delete these values:

```sh
PHEMERA_AUTHORITY__DATABASE__URL='postgres://phemera@db.example.com:5432/phemera?sslmode=verify-full' \
authority delete-unreferenced-secrets
```

It deletes every value that no asset refers to and that was stored more than an hour ago, then exits. The hour leaves the authority time to add the asset of a value it has just stored. The command measures it with the database's clock, so the clocks of the machines don't matter.

The command needs the same database settings as the authority and the same [database permissions](database.md). Like `authority migrate`, it doesn't wait for the database, and it refuses to run if the schema is older than it expects. Several runs at the same time don't get in each other's way, but there's no need for them.

## How it works

Before the authority stores a value, it adds a row for the value's reference to the table `stored_secrets` and commits it. Then it stores the value. Then it adds the asset and marks the row as referred to, in one transaction. A value can't reach the secret engine without a row, so the command finds every value whose asset was never added, even when the authority stopped halfway.

For each row that nothing refers to and that is older than an hour, the command locks the row, deletes the value and then deletes the row. If the value is already gone, it deletes only the row. If deleting the value fails, the row stays and the next run tries again.

If the authority adds an asset while the command deletes its value, the authority waits for the command, then reports an internal error, and the asset isn't created. Create it again. This only happens if more than an hour passed between storing the value and adding the asset.

## Logs and exit code

The command logs each value it deletes with the engine's name and the reference, never the value itself. At the end, it logs how many it deleted, how many it skipped and how many it couldn't delete.

It skips a row whose engine isn't set up, and logs a warning for it. It exits with an error if it couldn't delete a value, so a scheduler like a Kubernetes CronJob shows the run as failed.

## Scheduling

Run the command every few minutes, for example from a systemd timer or a Kubernetes CronJob. The page on [running in Kubernetes](kubernetes.md#unreferenced-passwords-and-keys) has a CronJob.
