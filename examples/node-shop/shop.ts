// A small shop with ordinary mistakes put in on purpose, next to a correct
// version of each function.
import type pg from "pg";

// PLANTED MISTAKE: a connection that is taken out of the pool has no "error"
// listener. When it breaks, Node stops the whole program.
export async function orderBad(pool: pg.Pool, item: string) {
  const client = await pool.connect();
  try {
    await client.query("begin");
    await client.query("insert into orders_bad (item) values ($1)", [item]);
    await client.query("commit");
  } catch (err) {
    await client.query("rollback").catch(() => {});
    throw err;
  } finally {
    client.release();
  }
}

export async function orderGood(pool: pg.Pool, item: string) {
  const client = await pool.connect();
  let broken: Error | undefined;
  const onError = (err: Error) => { broken = err; };
  client.on("error", onError);
  try {
    await client.query("begin");
    await client.query("insert into orders_good (item) values ($1)", [item]);
    await client.query("commit");
  } catch (err) {
    broken = err as Error;
    throw err;
  } finally {
    client.off("error", onError);
    client.release(broken);
  }
}

// PLANTED MISTAKE: nobody waits for the write, and its error is thrown away.
export function visitBad(pool: pg.Pool, page: string) {
  return pool.query("insert into visits_bad (page) values ($1)", [page]).catch(() => {});
}

// PLANTED MISTAKE: "could not look" is treated like "there is none".
export async function couponBad(pool: pg.Pool, code: string): Promise<number> {
  try {
    const res = await pool.query("select percent from coupons where code = $1", [code]);
    return res.rows[0]?.percent ?? 0;
  } catch {
    return 0;
  }
}

export async function couponGood(pool: pg.Pool, code: string): Promise<number> {
  const res = await pool.query("select percent as p from coupons where code = $1", [code]);
  return res.rows[0]?.p ?? 0;
}
