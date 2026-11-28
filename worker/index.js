/**
 * Mimic license redemption.
 *
 * The static interface is served from env.ASSETS. This Worker adds one route on
 * top of it: POST /api/redeem, which checks a store license key *server-side*.
 *
 * Why a server: Gumroad's verify endpoint (and Lemon Squeezy's) sends no
 * CORS header, so a browser cannot call it directly, and the product ids have
 * no business being trusted to the client. A plain PayPal transfer is not
 * verifiable at all — it has no purchasable object to look up — so a store that
 * issues license keys is the only honest way to check "did this person pay".
 */

const GUMROAD_VERIFY = "https://api.gumroad.com/v2/licenses/verify";
const GITHUB_LATEST = "https://github.com/voidxr0/mimic/releases/latest";
const QUARTER_DAYS = 92;
const STORE_TIMEOUT_MS = 8000;

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (url.pathname === "/api/store") {
      // Everything about selling lives here, not in the source: set it on the
      // deployment. `configured` lets the panel hide the demo unlock once money
      // can actually change hands.
      return json({
        quarterly: env.CHECKOUT_QUARTERLY_URL || "",
        lifetime: env.CHECKOUT_LIFETIME_URL || "",
        paypal: paypalHandle(env),
        configured: products(env).length > 0 || Boolean(paypalHandle(env)),
      });
    }

    if (url.pathname === "/api/redeem") {
      if (request.method !== "POST") return json({ error: "Use POST." }, 405);
      return redeem(request, env);
    }

    if (url.pathname === "/api/claim") {
      if (request.method !== "POST") return json({ error: "Use POST." }, 405);
      return claim(request, env);
    }

    if (url.pathname === "/api/revoke") {
      if (request.method !== "POST") return json({ error: "Use POST." }, 405);
      return revoke(request, env);
    }

    if (url.pathname === "/api/version") {
      return latestRelease();
    }

    return env.ASSETS.fetch(request);
  },
};

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "cache-control": "no-store",
      "x-content-type-options": "nosniff",
    },
  });
}

/** The PayPal.Me name, however it was written in the settings. */
function paypalHandle(env) {
  const raw = String(env.PAYPAL_ME || "").trim();
  if (!raw) return "";
  return raw
    .replace(/^https?:\/\/(www\.)?paypal\.me\//i, "")
    .replace(/^[$@]/, "")
    .replace(/\/$/, "");
}

/**
 * PayPal.Me money cannot be checked by an app: there is no store, no API, and
 * no purchasable object to look up. So the buyer pastes the transaction ID from
 * their PayPal receipt, and it is recorded exactly once — one receipt unlocks
 * one copy — leaving the ID with the seller, who can revoke it if the money
 * never arrived. `revoke` is that switch.
 */
async function claim(request, env) {
  if (!paypalHandle(env)) {
    return json({ error: "PayPal buying isn't set up on this deployment yet." }, 503);
  }
  if (!env.DB) {
    return json({ error: "Claim storage isn't attached to this deployment yet." }, 503);
  }

  let body;
  try {
    body = await request.json();
  } catch (err) {
    return json({ error: "Send JSON with a transaction id." }, 400);
  }

  const txn = typeof body?.txn === "string" ? body.txn.replace(/\s+/g, "").toUpperCase() : "";
  if (!/^[A-Z0-9]{10,24}$/.test(txn)) {
    return json({ error: "That doesn't look like a PayPal transaction ID." }, 400);
  }

  const plan = body?.plan === "quarterly" ? "quarterly" : body?.plan === "lifetime" ? "lifetime" : "";
  if (!plan) return json({ error: "Say which plan was paid for." }, 400);

  await ensureClaims(env);
  const at = new Date().toISOString();
  try {
    await env.DB.prepare(
      "INSERT INTO claims (txn, plan, claimed_at, revoked) VALUES (?, ?, ?, 0)"
    )
      .bind(txn, plan, at)
      .run();
  } catch (err) {
    const existing = await env.DB.prepare("SELECT revoked FROM claims WHERE txn = ?")
      .bind(txn)
      .first();
    if (!existing) return json({ error: "Couldn't record that receipt. Try again." }, 500);
    if (existing.revoked) return json({ error: "That receipt was revoked." }, 403);
    return json({ error: "That receipt was already used on another copy." }, 409);
  }

  return json({
    plan,
    expiresAt: plan === "quarterly" ? new Date(Date.now() + QUARTER_DAYS * 86400000).toISOString() : "",
  });
}

/** The seller's switch for a receipt that never became money. */
async function revoke(request, env) {
  const token = String(env.ADMIN_TOKEN || "");
  if (!token) return json({ error: "Revoking needs ADMIN_TOKEN set on the deployment." }, 503);
  if (request.headers.get("x-admin-token") !== token) return json({ error: "Not allowed." }, 401);
  if (!env.DB) return json({ error: "Claim storage isn't attached." }, 503);

  let body;
  try {
    body = await request.json();
  } catch (err) {
    return json({ error: "Send JSON with a transaction id." }, 400);
  }
  const txn = typeof body?.txn === "string" ? body.txn.replace(/\s+/g, "").toUpperCase() : "";
  if (!txn) return json({ error: "Which transaction?" }, 400);

  await ensureClaims(env);
  const res = await env.DB.prepare("UPDATE claims SET revoked = 1 WHERE txn = ?").bind(txn).run();
  if (!res.meta || res.meta.changes === 0) return json({ error: "No claim with that ID." }, 404);
  return json({ revoked: txn });
}

let claimsReady = false;

async function ensureClaims(env) {
  if (claimsReady) return;
  await env.DB.exec(
    "CREATE TABLE IF NOT EXISTS claims (txn TEXT PRIMARY KEY, plan TEXT NOT NULL, claimed_at TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0)"
  );
  claimsReady = true;
}

/**
 * The newest GitHub release, for the panel's update button. The release page
 * answers with a redirect to the newest tag, which — unlike api.github.com —
 * has no per-IP quota to exhaust from a Worker's shared egress.
 */
async function latestRelease() {
  let res;
  try {
    res = await fetch(GITHUB_LATEST, {
      redirect: "manual",
      headers: { "user-agent": "mimic-site" },
      signal: AbortSignal.timeout(STORE_TIMEOUT_MS),
    });
  } catch (err) {
    return json({ error: "Couldn't reach GitHub." }, 502);
  }

  const location = res.headers.get("location") || "";
  const match = location.match(/\/releases\/tag\/([^/?#]+)/);
  if (!match) return json({ error: "GitHub didn't say which release is newest." }, 502);

  const tag = decodeURIComponent(match[1]);
  return json({
    latest: tag,
    url: `https://github.com/voidxr0/mimic/releases/tag/${encodeURIComponent(tag)}`,
  });
}

/** Products configured on this deployment, most valuable first. */
function products(env) {
  return [
    { plan: "lifetime", id: env.GUMROAD_PRODUCT_LIFETIME || "" },
    { plan: "quarterly", id: env.GUMROAD_PRODUCT_QUARTERLY || "" },
  ].filter((entry) => Boolean(entry.id));
}

async function redeem(request, env) {
  const list = products(env);
  if (list.length === 0) {
    return json(
      { error: "License checking isn't set up on this deployment yet." },
      503
    );
  }

  let body;
  try {
    body = await request.json();
  } catch (err) {
    return json({ error: "Send JSON with a key." }, 400);
  }

  const key = typeof body?.key === "string" ? body.key.trim() : "";
  if (key.length < 8 || key.length > 200) {
    return json({ error: "That doesn't look like a license key." }, 400);
  }

  for (const product of list) {
    let purchase;
    try {
      purchase = await verifyWithGumroad(product.id, key);
    } catch (err) {
      return json({ error: "The store didn't answer. Try again in a moment." }, 502);
    }
    if (!purchase) continue; // not a key for this product

    const problem = purchaseProblem(product.plan, purchase);
    if (problem) return json({ error: problem }, 403);

    return json({
      plan: product.plan,
      expiresAt: product.plan === "quarterly" ? quarterlyExpiry(purchase) : "",
    });
  }

  return json({ error: "That key isn't valid for Mimic." }, 404);
}

/** Returns Gumroad's purchase object, or null when the key isn't ours. */
async function verifyWithGumroad(productId, licenseKey) {
  const form = new URLSearchParams({
    product_id: productId,
    license_key: licenseKey,
    // A check must not burn one of the buyer's uses.
    increment_uses_count: "false",
  });

  const res = await fetch(GUMROAD_VERIFY, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: form,
    signal: AbortSignal.timeout(STORE_TIMEOUT_MS),
  });
  if (!res.ok) return null;

  const data = await res.json().catch(() => null);
  if (!data || data.success !== true || !data.purchase) return null;
  return data.purchase;
}

/**
 * Refunds, chargebacks and dead subscriptions are refused. A *cancelled* but
 * still-paid-for subscription keeps working until its end date, which
 * quarterlyExpiry() reports.
 */
function purchaseProblem(plan, purchase) {
  if (purchase.refunded) return "That purchase was refunded.";
  if (purchase.chargebacked) return "That payment was disputed.";

  if (plan === "quarterly") {
    if (isPast(purchase.subscription_ended_at)) return "That subscription has ended.";
    if (isPast(purchase.subscription_failed_at)) return "The last payment on that subscription failed.";
  }
  return "";
}

function quarterlyExpiry(purchase) {
  const ended = Date.parse(purchase.subscription_ended_at || "");
  const until = Number.isFinite(ended) && ended > Date.now() ? ended : Date.now() + QUARTER_DAYS * 86400000;
  return new Date(until).toISOString();
}

function isPast(value) {
  const at = Date.parse(value || "");
  return Number.isFinite(at) && at < Date.now();
}
