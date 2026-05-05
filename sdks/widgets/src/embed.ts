import { QueueHealthBadge } from "./queue-health-badge.js";
import { IncidentFeed } from "./incident-feed.js";
import { SLOGauge } from "./slo-gauge.js";
import { MiniTopology } from "./mini-topology.js";
import { CostSparkline } from "./cost-sparkline.js";

type WidgetInstance = QueueHealthBadge | IncidentFeed | SLOGauge | MiniTopology | CostSparkline;

const instances: WidgetInstance[] = [];

function initWidget(el: HTMLElement): WidgetInstance | null {
  const type = el.getAttribute("data-wg-widget");
  const baseUrl = el.getAttribute("data-wg-url") ?? "";
  const token = el.getAttribute("data-wg-token") ?? undefined;

  if (!baseUrl) {
    console.warn("[workergraph] Missing data-wg-url on", el);
    return null;
  }

  switch (type) {
    case "queue-health": {
      const queueId = el.getAttribute("data-wg-queue") ?? "";
      if (!queueId) { console.warn("[workergraph] Missing data-wg-queue"); return null; }
      return new QueueHealthBadge({ element: el, queueId, baseUrl, token });
    }
    case "incident-feed": {
      const limit = parseInt(el.getAttribute("data-wg-limit") ?? "5", 10);
      return new IncidentFeed({ element: el, baseUrl, token, limit });
    }
    case "slo-gauge": {
      const sloId = el.getAttribute("data-wg-slo") ?? "";
      if (!sloId) { console.warn("[workergraph] Missing data-wg-slo"); return null; }
      return new SLOGauge({ element: el, sloId, baseUrl, token });
    }
    case "mini-topology": {
      return new MiniTopology({ el, baseUrl, token });
    }
    case "cost-sparkline": {
      const queueId = el.getAttribute("data-wg-queue") ?? undefined;
      return new CostSparkline({ el, baseUrl, token, queueId });
    }
    default:
      console.warn(`[workergraph] Unknown widget type: ${type}`);
      return null;
  }
}

export function scan(root: ParentNode = document): void {
  root.querySelectorAll<HTMLElement>("[data-wg-widget]").forEach((el) => {
    if (el.hasAttribute("data-wg-initialized")) return;
    const w = initWidget(el);
    if (w) {
      instances.push(w);
      el.setAttribute("data-wg-initialized", "true");
    }
  });
}

export function destroyAll(): void {
  instances.forEach((w) => w.destroy());
  instances.length = 0;
}

// Auto-scan on DOMContentLoaded when loaded as a script
if (typeof document !== "undefined") {
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => scan());
  } else {
    scan();
  }
}
