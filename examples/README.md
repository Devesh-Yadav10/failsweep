# Examples

Two small shops, one in Go and one in TypeScript. All their tests pass, although
the code has mistakes put in on purpose. A name that ends in `Bad` has a
mistake; the same name with `Good` is a correct version.

| Shop | Function | Mistake | What failsweep says |
|---|---|---|---|
| Go | `ChargeBad` | Tries again after a lost answer | duplicate write |
| Go | `ImportBad` | The same, with `COPY` | duplicate write |
| Go | `AuditBad` | Throws an error away | silent loss |
| Go | `DiscountBad` | "Could not look" counts as "no discount" | ignored error |
| Go | `NameFreeBad` | Turns every error into "not free" | hidden error |
| Go | `StockBad` | Sets no time limit | stuck, with `--faults hang` |
| TypeScript | `orderBad` | No listener for a broken connection | crash |
| TypeScript | `visitBad` | Throws an error away | silent loss |
| TypeScript | `couponBad` | "Could not look" counts as "no coupon" | ignored error |

Try one, with a Postgres on your computer:

```
cd go-shop
export DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres
failsweep
```

For the TypeScript shop, run `npm install` once, then `failsweep -- npm test`.

`check.sh` runs both and compares the findings with `expected.txt`.
