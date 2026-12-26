# shapito

First version of part one: turns an idea into requirements that can be checked.
It keeps documents with passports, an append-only journal and the text of every revision. The steps are in
[`method/shapito.md`](../method/shapito.md), the decisions behind them in
[research 012](../research/012-decisions-and-drift/README.md) (in Russian).

```bash
cd shapito && go build -o ~/.local/bin/shapito .
```

`record/` is the first package of the agent factory: the only way into its event log and decisions. No command uses it yet.

Known limit: an edited or damaged journal line is noticed, a line deleted as a whole is not. Linking lines into a chain would
catch that, but would break merging parallel branches.

Not there yet: renamed, duplicate and missing files, merging parallel branches, protected roles.
`-as NAME` records who acted, but nothing proves it: an agent under your account can call itself the owner.
macOS and Linux only.
