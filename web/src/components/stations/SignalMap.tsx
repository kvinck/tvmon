import { Badge, Box, Group, Paper, Stack, Text, Title, useComputedColorScheme } from "@mantine/core";
import { Handle, NodeProps, NodeTypes, Position, ReactFlow } from "@xyflow/react";
import { PLPLockBadge } from "@/components/Badges";
import { buildSignalMap, GroupNode, OwnerNode, RFNode } from "@/components/stations/signalMapLayout";
import { STANDARD_COLOR } from "@/theme";
import { Signaling, Station } from "@/types/api";
import { bitrate } from "@/utils/format";

function RFNodeView({ data }: NodeProps<RFNode>) {
  return (
    <Paper withBorder p="xs" w={200}>
      <Text fw={600}>{data.title}</Text>
      <Text size="xs" c="dimmed">
        {data.detail}
      </Text>
      <Handle type="source" position={Position.Right} isConnectable={false} />
    </Paper>
  );
}

function GroupNodeView({ data }: NodeProps<GroupNode>) {
  return (
    <Paper withBorder p="xs" w={300}>
      <Handle type="target" position={Position.Left} isConnectable={false} />
      <Group justify="space-between" mb={4}>
        <Text size="sm" fw={600}>
          {data.plps.length > 0 ? `PLP ${data.plps.map((p) => p.id).join(" + ")}` : "Default PLP"}
        </Text>
        <Text size="xs" c="dimmed">
          {data.error ? "not captured" : bitrate(data.bps)}
        </Text>
      </Group>
      <Stack gap={4}>
        {data.plps.map((p) => (
          <Group key={p.id} justify="space-between" wrap="nowrap" h={24}>
            <Text size="xs">
              PLP {p.id}{" "}
              <Text span size="xs" c="dimmed">
                {p.detail}
              </Text>
            </Text>
            <PLPLockBadge locked={p.locked} />
          </Group>
        ))}
      </Stack>
      <Handle type="source" position={Position.Right} isConnectable={false} />
    </Paper>
  );
}

function OwnerNodeView({ data }: NodeProps<OwnerNode>) {
  let detail = bitrate(data.bps);
  if (data.idle) detail = data.broadbandRequired ? "Broadband only" : "No broadcast traffic";
  return (
    <Paper withBorder p="xs" w={240} opacity={data.idle ? 0.6 : 1}>
      <Handle type="target" position={Position.Left} isConnectable={false} />
      <Group justify="space-between" wrap="nowrap">
        <Text size="sm" fw={600} truncate>
          {data.name}
        </Text>
        <Group gap={4} wrap="nowrap">
          {data.protected && (
            <Badge size="xs" variant="light">
              DRM
            </Badge>
          )}
          {data.hidden && (
            <Badge size="xs" variant="light" color="gray">
              Hidden
            </Badge>
          )}
        </Group>
      </Group>
      <Text size="xs" c="dimmed">
        {data.kind === "datacast" ? "Datacast · " : ""}
        {detail}
      </Text>
    </Paper>
  );
}

const NODE_TYPES: NodeTypes = { rf: RFNodeView, plpGroup: GroupNodeView, owner: OwnerNodeView };

/** How the RF channel carries PLP selections and each selection carries services, from the latest signaling. */
export default function SignalMap({ station, snapshot }: { station: Station; snapshot: Signaling | null }) {
  const scheme = useComputedColorScheme("light");
  const { nodes, edges, height } = buildSignalMap(station, snapshot, STANDARD_COLOR.atsc3);
  return (
    <Paper withBorder p="md">
      <Title order={4}>Signal map</Title>
      <Text size="sm" c="dimmed" mb="sm">
        {snapshot ?
          "Line width shows each path's share of the captured traffic."
        : "Services appear once broadcast signaling has been read."}
      </Text>
      <Box h={height + 48}>
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={NODE_TYPES}
          colorMode={scheme}
          fitView
          fitViewOptions={{ padding: 0.05, maxZoom: 1 }}
          nodesDraggable={false}
          nodesConnectable={false}
          elementsSelectable={false}
          zoomOnScroll={false}
          preventScrolling={false}
          panOnDrag={false}
          zoomOnPinch={false}
          zoomOnDoubleClick={false}
        />
      </Box>
    </Paper>
  );
}
