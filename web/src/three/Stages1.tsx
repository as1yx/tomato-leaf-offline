import { useMemo, useRef } from "react";
import { useFrame } from "@react-three/fiber";
import * as THREE from "three";

import type { ChannelSet } from "../lib/textures";
import { ImageCard } from "./Scene";

// ------------------------------------------------------ stage 0: original

export function StageOriginal({
  channels,
  onTap,
  focused,
  reduced,
}: {
  channels: ChannelSet;
  onTap: (name: string | null) => void;
  focused: string | null;
  reduced: boolean;
}) {
  return (
    <ImageCard
      texture={channels.full}
      name="original"
      size={4.6}
      position={[0, 0.5, 0]}
      onTap={onTap}
      focused={focused}
      dimmed={false}
      reduced={reduced}
    />
  );
}

// --------------------------------------------------------- stage 1: crop

export function StageCrop({
  channels,
  onTap,
  focused,
  phase,
  reduced,
}: {
  channels: ChannelSet;
  onTap: (name: string | null) => void;
  focused: string | null;
  phase: number;
  reduced: boolean;
}) {
  const lift = useRef<THREE.Group>(null);
  const t = Math.min(1, phase * 1.6);
  useFrame(() => {
    if (lift.current) {
      lift.current.position.z = t * 0.9;
      const s = 1 + t * 0.12;
      lift.current.scale.setScalar(s);
    }
  });
  return (
    <group>
      <ImageCard
        texture={channels.full}
        name="crop-source"
        size={4.6}
        position={[0, 0.5, 0]}
        onTap={onTap}
        focused={focused}
        dimmed={false}
        reduced={reduced}
      />
      <group ref={lift} position={[0, 0.5, 0.02]}>
        <ImageCard
          texture={channels.full}
          name="crop-224"
          size={3.0}
          position={[0, 0, 0]}
          onTap={onTap}
          focused={focused}
          dimmed={false}
          reduced={reduced}
          border="#c6f585"
        />
      </group>
      <CropFrame />
    </group>
  );
}

function CropFrame() {
  const mat = useRef<THREE.LineBasicMaterial>(null);
  const geometry = useMemo(() => {
    const half = 2.3;
    const points = [
      new THREE.Vector3(-half, -half, 0.05),
      new THREE.Vector3(half, -half, 0.05),
      new THREE.Vector3(half, half, 0.05),
      new THREE.Vector3(-half, half, 0.05),
      new THREE.Vector3(-half, -half, 0.05),
    ];
    return new THREE.BufferGeometry().setFromPoints(points);
  }, []);
  return (
    <lineLoop geometry={geometry} position={[0, 0.5, 0]}>
      <lineBasicMaterial ref={mat} color="#c6f585" linewidth={2} />
    </lineLoop>
  );
}

// ----------------------------------------------------- stage 2: channels

export function StageChannels({
  channels,
  onTap,
  focused,
  reduced,
}: {
  channels: ChannelSet;
  onTap: (name: string | null) => void;
  focused: string | null;
  reduced: boolean;
}) {
  const items: { name: string; texture: THREE.Texture; x: number; border: string }[] = [
    { name: "ch-r", texture: channels.red, x: -3.1, border: "#b34a3a" },
    { name: "ch-g", texture: channels.green, x: 0, border: "#3f7a4f" },
    { name: "ch-b", texture: channels.blue, x: 3.1, border: "#3a5f8a" },
  ];
  return (
    <group>
      {items.map((item, index) => (
        <ImageCard
          key={item.name}
          texture={item.texture}
          name={item.name}
          size={2.7}
          position={[item.x, 0.5, 0]}
          index={index}
          onTap={onTap}
          focused={focused}
          dimmed={focused !== null}
          reduced={reduced}
          border={item.border}
        />
      ))}
    </group>
  );
}

// ------------------------------------------------------ stage 3: z stack

export function StageStack({
  channels,
  onTap,
  focused,
  phase,
  reduced,
}: {
  channels: ChannelSet;
  onTap: (name: string | null) => void;
  focused: string | null;
  phase: number;
  reduced: boolean;
}) {
  const spread = Math.min(1, phase * 1.4);
  const gap = 1.9 * spread;
  const items: { name: string; texture: THREE.Texture; z: number; border: string }[] = [
    { name: "st-r", texture: channels.red, z: gap, border: "#b34a3a" },
    { name: "st-g", texture: channels.green, z: 0, border: "#3f7a4f" },
    { name: "st-b", texture: channels.blue, z: -gap, border: "#3a5f8a" },
  ];
  return (
    <group position={[0, 0.5, 0]}>
      {items.map((item, index) => (
        <ImageCard
          key={item.name}
          texture={item.texture}
          name={item.name}
          size={3.0}
          position={[0, 0, item.z]}
          index={index}
          onTap={onTap}
          focused={focused}
          dimmed={focused !== null}
          reduced={reduced}
          border={item.border}
        />
      ))}
    </group>
  );
}

export { THREE as _THREE };
