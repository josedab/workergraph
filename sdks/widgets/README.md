# @workergraph/widgets

Lightweight, embeddable JavaScript widgets for WorkerGraph. Zero dependencies — vanilla DOM APIs only.

## Widgets

| Widget | Description | Size |
|--------|-------------|------|
| `QueueHealthBadge` | Inline badge showing queue status & depth | ~2 KB |
| `IncidentFeed` | Mini feed of recent incidents with severity | ~2 KB |
| `SLOGauge` | SVG circular gauge for SLO budget remaining | ~2 KB |

## Installation

```bash
npm install @workergraph/widgets
```

## Usage

### Vanilla JS (Auto-Embed)

Add data attributes to any HTML element and include the embed script:

```html
<!-- Queue health badge -->
<div data-wg-widget="queue-health"
     data-wg-queue="q-1"
     data-wg-url="https://api.example.com"
     data-wg-token="wg_read_xxxxx"></div>

<!-- Incident feed -->
<div data-wg-widget="incident-feed"
     data-wg-url="https://api.example.com"
     data-wg-limit="5"></div>

<!-- SLO gauge -->
<div data-wg-widget="slo-gauge"
     data-wg-slo="slo-api-latency"
     data-wg-url="https://api.example.com"></div>

<script type="module">
  import '@workergraph/widgets/dist/embed.js';
</script>
```

The embed script auto-scans the DOM on load. Call `scan()` again after dynamically adding elements.

### Programmatic API

```typescript
import { QueueHealthBadge, IncidentFeed, SLOGauge } from '@workergraph/widgets';

// Queue health badge
const badge = new QueueHealthBadge({
  element: document.getElementById('badge')!,
  queueId: 'q-1',
  baseUrl: 'https://api.example.com',
  token: 'wg_read_xxxxx',       // optional
  refreshInterval: 30000,        // default: 30s
});

// Incident feed
const feed = new IncidentFeed({
  element: document.getElementById('feed')!,
  baseUrl: 'https://api.example.com',
  limit: 5,                      // default: 5
  refreshInterval: 60000,        // default: 60s
});

// SLO gauge
const gauge = new SLOGauge({
  element: document.getElementById('gauge')!,
  sloId: 'slo-api-latency',
  baseUrl: 'https://api.example.com',
  size: 120,                     // default: 120px
});

// Cleanup
badge.destroy();
feed.destroy();
gauge.destroy();
```

### React

```tsx
import { useEffect, useRef } from 'react';
import { QueueHealthBadge } from '@workergraph/widgets';

function QueueBadge({ queueId, baseUrl, token }: {
  queueId: string; baseUrl: string; token?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!ref.current) return;
    const badge = new QueueHealthBadge({
      element: ref.current,
      queueId,
      baseUrl,
      token,
    });
    return () => badge.destroy();
  }, [queueId, baseUrl, token]);

  return <div ref={ref} />;
}
```

### Backstage Plugin Integration

Use inside a Backstage card component:

```tsx
import { QueueHealthBadge } from '@workergraph/widgets';

export const QueueHealthCard = () => {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!ref.current) return;
    const badge = new QueueHealthBadge({
      element: ref.current,
      queueId: 'q-main',
      baseUrl: '/api/proxy/workergraph',
    });
    return () => badge.destroy();
  }, []);

  return (
    <InfoCard title="Queue Health">
      <div ref={ref} />
    </InfoCard>
  );
};
```

### Notion / Grafana / HTML Embed

Use an `<iframe>` pointing to a minimal HTML page:

```html
<!DOCTYPE html>
<html>
<body>
  <div data-wg-widget="slo-gauge"
       data-wg-slo="slo-api-latency"
       data-wg-url="https://api.example.com"
       data-wg-token="wg_read_xxxxx"></div>
  <script type="module">
    import '@workergraph/widgets/dist/embed.js';
  </script>
</body>
</html>
```

In Grafana, use a Text panel with HTML mode. In Notion, use the Embed block with the hosted HTML URL.

## API Client

The underlying API client can be used directly:

```typescript
import { WorkerGraphAPI } from '@workergraph/widgets';

const api = new WorkerGraphAPI({
  baseUrl: 'https://api.example.com',
  token: 'wg_read_xxxxx',
});

const queues = await api.fetchQueues();
const incidents = await api.fetchIncidents(10);
const slos = await api.fetchSLOs();
```

## Building

```bash
npm install
npm run build    # one-time build
npm run dev      # watch mode
```

## Resources

- 📖 [Documentation](https://workergraph.dev)
- 📡 [REST API Reference](https://workergraph.dev/docs/api-reference/rest-api)
- 📝 [Changelog](https://github.com/workergraph/workergraph/blob/main/CHANGELOG.md)
- 🤝 [Contributing](https://github.com/workergraph/workergraph/blob/main/CONTRIBUTING.md)

## License

MIT
