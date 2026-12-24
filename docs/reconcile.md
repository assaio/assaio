# Reconciling against the vendor's own numbers

Every `$` assaio prints is an **estimate** based on local token counts and public pay-as-you-go
rates. `assaio-agent reconcile` checks that estimate against a vendor's billed amount, the only
check from outside assaio.

```
assaio-agent reconcile ~/Downloads/usage.csv --since 30d
```

No credentials or network access are needed. You download the export from the vendor console, so the
tool never holds a key that can access your account data.

## Getting an export

Vendor console locations vary and change often. Look for "usage", "billing", "cost", or "activity",
then an **Export** or **Download CSV** control. Any export works if every row has a **date** and
**amount**. Model and token columns add detail; the report notes when they are missing.

## Column binding

assaio has never read a real vendor export, so it has **no vendor profiles** and makes no unverified
format support claims. It binds columns by header alias and prints the binding:

```
  read as     day=Usage Date  cost=Cost USD  model=Model  currency=Currency
```

Check that line. If a column bound incorrectly or an alias was missed, specify the binding:

```
assaio-agent reconcile usage.csv --map cost=amount,day=usage_date,model=sku
```

Only `day` and `cost` are required. If a `--map` entry names a missing column, even for an
optional field, the run stops with an error listing the columns it found. assaio ignores a UTF-8
byte-order mark at the start of the file so the first column still binds.

- **Currency.** Every stated currency counts, even on skipped rows. Any currency other than USD
  stops the run with an error, including when mixed with USD. assaio does not invent a conversion
  rate. If no row states a currency, assaio reads the amounts as USD and says so in the output.
- **Amounts.** A comma separates thousands only in forms like `1,234` or `1,234.56`. Any other
  comma, as in `12,50` or `0,500`, makes the amount unreadable. `NaN` and `Inf` are invalid.
  assaio accepts a dollar sign, the letters USD and parentheses for a credit.
- **Skipped rows.** assaio skips rows with an unreadable date or amount. The output gives the
  number skipped and warns that the vendor total is short by the amounts those rows held.
- **Tokens.** Token counts follow the same comma rule. An unreadable token count does not cause
  assaio to skip the row.
- **Empty comparisons.** A header with no rows or an export with no readable rows stops the run
  with an error. Neither produces a $0 comparison.

Exports over 64 MiB are rejected. Narrow the date range and retry.

## Reading the output

**Compare scope first.** An export's date window rarely matches the query window. Comparing
different windows confuses a date difference with a money difference. The tool computes the overlap
before any delta and prints the amount excluded from each side. If the windows share no dates,
for example when the export ends before the query starts, the run stops with an error naming both
date ranges. It prints neither $0.00 nor a matching total. Widen the query window with `--since`
or use another export.

**The estimate may be a band.** Usage assaio reads but cannot price is excluded from the estimate.
Instead, it sets the top of a band by extrapolating the window's own $/token. This is crude because
cache reads and completion tokens cost different amounts, so the extrapolation defines a range and
never appears as its own figure.

**Only evidenced causes are named.** The tool calculates a per-model cause only when both sides use
some identical model names. If the vendor says `claude-sonnet-4.5` and logs say
`claude-sonnet-4-5-20250929`, it reports that the names have no overlap instead of guessing a match.

**The residual is the point.** The tool prints any delta left after named causes as *unexplained
delta*. It neither rounds it away, assigns it to another cause, nor adjusts either side to erase it.
An unexplained delta is a valid result.

## What it cannot check

Printed on every run so missing coverage is clear:

- line counts, edit attribution, or per-session splits; exports bill aggregates
- anything on a **flat-rate plan**; subscriptions bill for the plan, not per token, so there is no
  per-token actual to compare
- whether the price table is correct; this checks where totals land, not what each token should cost

## Contributing a capture

`internal/reconcile/testdata/` contains a **constructed** sample, labeled like traces in
`internal/calibration`. One redacted real export containing only date, model, token count, amount,
and currency would change its label to `real` and let aliases be checked against a vendor's actual
format.
