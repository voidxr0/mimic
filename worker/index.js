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
const QUARTER_DAYS = 92;
const STORE_TIMEOUT_MS = 8000;

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (url.pathname === "/api/store") {
      // Checkout links live here, not in the source: set them on the deployment.
      // `configured` lets the panel hide the demo unlock once keys can be checked.
      return json({
        quarterly: env.CHECKOUT_QUARTERLY_URL || "",
        lifetime: env.CHECKOUT_LIFETIME_URL || "",
        configured: products(env).length > 0,
      });
    }

    if (url.pathname === "/api/redeem") {
      if (request.method !== "POST") return json({ error: "Use POST." }, 405);
      return redeem(request, env);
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
