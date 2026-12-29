// Ordinary tests. None of them knows anything about failures.
import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import pg from "pg";
import { couponBad, couponGood, orderBad, orderGood, visitBad } from "./shop.ts";

const pool = new pg.Pool({ connectionString: process.env.DATABASE_URL, query_timeout: 5000 });
pool.on("error", () => {});

before(async () => {
  await pool.query(`
    create table if not exists orders_bad (item text);
    create table if not exists orders_good (item text);
    create table if not exists visits_bad (page text);
    create table if not exists coupons (code text, percent int);`);
});
after(() => pool.end());

test("orderBad", () => orderBad(pool, "pen"));
test("orderGood", () => orderGood(pool, "pen"));
test("visitBad", () => visitBad(pool, "/home"));
test("couponBad", async () => assert.equal(await couponBad(pool, "none"), 0));
test("couponGood", async () => assert.equal(await couponGood(pool, "none"), 0));
