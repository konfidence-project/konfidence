# Tag

Use Tag for metadata, categories, identifiers, counts and state displays.
It is the only label implementation; Badge and StatusBadge are no longer exported.

```svelte
<script lang="ts">
  import { Tag } from "@konfidence/design-system/components";
</script>

<Tag color="teal" icon="navigation-right-arrow">Promotion</Tag>
<Tag mono size="xs">US-30</Tag>
<Tag status="healthy" shape="pill" variant="filled" size="md" showDot>Healthy</Tag>
<Tag status="waiting" shape="pill" variant="filled" size="lg" showDot animated>Waiting</Tag>
<Tag color="blue" shape="pill" href="/promotions">Promotions</Tag>
```

## Options and defaults

The presentation options are independent. In particular, neither `shape` nor
`status` changes size, typography, dot visibility, animation or interaction.

| Option        | Default                              | Behavior                                                                        |
| ------------- | ------------------------------------ | ------------------------------------------------------------------------------- |
| `color`       | Neutral, or the known status palette | Twelve color palettes plus neutral; explicitly supplied color overrides status. |
| `status`      | Unset                                | Free-form presentation state, not an API enum or validation rule.               |
| `shape`       | `rounded`                            | Rounded corners or `pill`; changes only the radius.                             |
| `variant`     | `subtle`                             | Tinted surface and border or `filled` state surface.                            |
| `size`        | `sm`                                 | `xs`, `sm`, `md` or `lg`, with shared geometry for both shapes.                 |
| `icon`        | Unset                                | Optional decorative SAP icon.                                                   |
| `showDot`     | `false`                              | Optional decorative dot, which can accompany an icon.                           |
| `animated`    | `false`                              | Pulses the dot only when it is shown; reduced motion stops the pulse.           |
| `mono`        | `false`                              | Monospace text for identifiers and hashes.                                      |
| `wrap`        | `false`                              | Allows long labels to wrap inside the available width.                          |
| `interactive` | `false`                              | Native button when no `href` is supplied.                                       |
| `href`        | Unset                                | Native link, with normal modified-click, history and keyboard behavior.         |
| `disabled`    | `false`                              | Native disabled button; links remove `href` and suppress click callbacks.       |

The visible `children` snippet is required. `class`, `style`, native event handlers
and HTML/ARIA attributes are forwarded to the appropriate element. Static spans
do not accept an `onclick` handler. Keyboard focus remains visible in forced colors.
Consumer width utilities such as `max-w-48` override the low-specificity width default.
Content stays centered when a width is supplied; explicit alignment utilities
such as `justify-start` can override that default.

The size presets retain the existing heights and typography. Horizontal padding
is symmetric at every size, with and without icons or dots:

| Size | Height at default theme scale | Text                |
| ---- | ----------------------------- | ------------------- |
| `xs` | 20px                          | 12px, medium weight |
| `sm` | 24px                          | 12px, medium weight |
| `md` | Approximately 27px            | 12px, semibold      |
| `lg` | Approximately 32px            | 13px, semibold      |

Known statuses include healthy, warning, degraded, error, promoting, deploying,
queued, waiting, ready, blocked, active, succeeded, failed, rejected and superseded.
An unknown status without an explicit color retains an unstyled, inherited-text
fallback for the filled variant; the subtle variant uses the neutral palette.
The status is exposed as `data-status`; applications continue to own domain-state mapping.

## Migration

Replace imports and markup of Badge and StatusBadge with Tag. There are no aliases
or compatibility wrappers. Preserve the old appearance with explicit options:

| Previous use               | Tag options                                       |
| -------------------------- | ------------------------------------------------- |
| Tag `size="sm"`            | `size="xs"`                                       |
| Tag `size="md"` or default | `size="sm"` or default                            |
| Badge/StatusBadge default  | `shape="pill" variant="filled" size="md" showDot` |
| Badge `size="md"`          | `shape="pill" variant="filled" size="lg" showDot` |

Carry over explicit color, variant, animation and dot visibility. Former Badge and
StatusBadge gallery hashes and query links resolve to `/#component-Tag`.
