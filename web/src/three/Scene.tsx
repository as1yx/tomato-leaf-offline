import { useCallback, useEffect, useMemo, useRef } from "react";
import { useFrame, useThree } from "@react-three/fiber";
import * as THREE from "three";

// ---------------------------------------------------------------- lighting

export function Lighting() {
  return (
    <>
      <ambientLight intensity={0.62} color="#eef4da" />
      <directionalLight
        position={[7, 11, 6]}
        intensity={1.5}
        color="#fff7df"
        castShadow
        shadow-mapSize-width={2048}
        shadow-mapSize-height={2048}
        shadow-camera-near={1}
        shadow-camera-far={44}
        shadow-camera-left={-14}
        shadow-camera-right={14}
        shadow-camera-top={14}
        shadow-camera-bottom={-14}
        shadow-bias={-0.0004}
      />
      <directionalLight position={[-8, 4, -7]} intensity={0.45} color="#bfd8c8" />
      <spotLight position={[0, 14, 2]} angle={0.5} penumbra={0.9} intensity={0.55} color="#e4f2cd" />
    </>
  );
}

// A soft ground that receives the shadows and grounds the space.
export function Floor() {
  return (
    <mesh rotation={[-Math.PI / 2, 0, 0]} position={[0, -3.1, 0]} receiveShadow>
      <circleGeometry args={[22, 96]} />
      <meshStandardMaterial color="#e7eddd" roughness={0.97} metalness={0} />
    </mesh>
  );
}

// ---------------------------------------------------------------- orbit

export interface OrbitState {
  theta: number;
  phi: number;
  radius: number;
  targetTheta: number;
  targetPhi: number;
  targetRadius: number;
  dragging: boolean;
  pinching: boolean;
  moved: boolean;
}

export const HOME = { theta: 0.38, phi: 1.16, radius: 12.4 };

export function useOrbit(onInteract: () => void) {
  const state = useRef<OrbitState>({
    theta: HOME.theta,
    phi: HOME.phi,
    radius: HOME.radius,
    targetTheta: HOME.theta,
    targetPhi: HOME.phi,
    targetRadius: HOME.radius,
    dragging: false,
    pinching: false,
    moved: false,
  });
  const idle = useRef(0);
  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const pinchDistance = useRef(0);

  const reset = useCallback(() => {
    const s = state.current;
    s.targetTheta = HOME.theta;
    s.targetPhi = HOME.phi;
    s.targetRadius = HOME.radius;
  }, []);

  const handlers = useMemo(() => {
    const s = state.current;
    return {
      onPointerDown: (event: React.PointerEvent) => {
        (event.target as HTMLElement).setPointerCapture?.(event.pointerId);
        pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
        if (pointers.current.size === 1) {
          s.dragging = true;
          s.moved = false;
        } else if (pointers.current.size === 2) {
          s.dragging = false;
          s.pinching = true;
          const pts = [...pointers.current.values()];
          pinchDistance.current = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
        }
        idle.current = 0;
        onInteract();
      },
      onPointerMove: (event: React.PointerEvent) => {
        if (!pointers.current.has(event.pointerId)) {
          return;
        }
        const prev = pointers.current.get(event.pointerId)!;
        pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
        if (s.pinching && pointers.current.size === 2) {
          const pts = [...pointers.current.values()];
          const distance = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
          s.targetRadius = THREE.MathUtils.clamp(
            s.targetRadius * (pinchDistance.current / Math.max(distance, 1)),
            7,
            27,
          );
          pinchDistance.current = distance;
          idle.current = 0;
          onInteract();
          return;
        }
        if (!s.dragging) {
          return;
        }
        const dx = event.clientX - prev.x;
        const dy = event.clientY - prev.y;
        if (Math.abs(dx) + Math.abs(dy) > 2) {
          s.moved = true;
        }
        s.targetTheta -= dx * 0.005;
        s.targetPhi = THREE.MathUtils.clamp(s.targetPhi - dy * 0.005, 0.3, 2.55);
        idle.current = 0;
        onInteract();
      },
      endPointer: (event: React.PointerEvent) => {
        pointers.current.delete(event.pointerId);
        if (pointers.current.size < 2) {
          s.pinching = false;
        }
        if (pointers.current.size === 0) {
          s.dragging = false;
        }
      },
      onPointerUp: (event: React.PointerEvent) => {
        handlers.endPointer(event);
      },
      onPointerCancel: (event: React.PointerEvent) => {
        handlers.endPointer(event);
      },
      onPointerLeave: (event: React.PointerEvent) => {
        handlers.endPointer(event);
      },
      onWheel: (event: React.WheelEvent) => {
        s.targetRadius = THREE.MathUtils.clamp(s.targetRadius + event.deltaY * 0.014, 7, 27);
        idle.current = 0;
        onInteract();
      },
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [onInteract]);

  return { state, idle, handlers, reset };
}

export function CameraRig({
  orbit,
  focus,
  reduced,
}: {
  orbit: ReturnType<typeof useOrbit>;
  focus: string | null;
  reduced: boolean;
}) {
  const { camera } = useThree();
  const home = useMemo(() => new THREE.Vector3(0, 0.3, 0), []);
  const focusTarget = useMemo(() => new THREE.Vector3(), []);
  const current = useMemo(() => new THREE.Vector3(0, 0.3, 0), []);

  useFrame((root, delta) => {
    const s = orbit.state.current;
    orbit.idle.current += delta;
    const isIdle = orbit.idle.current > 3.4 && !s.dragging && !s.pinching && !focus;
    if (isIdle) {
      s.targetTheta += (HOME.theta - s.targetTheta) * 0.014;
      s.targetPhi += (HOME.phi - s.targetPhi) * 0.014;
      s.targetRadius += (HOME.radius - s.targetRadius) * 0.014;
    }
    const ease = reduced ? 1 : 1 - Math.exp(-7.5 * delta);
    s.theta += (s.targetTheta - s.theta) * ease;
    s.phi += (s.targetPhi - s.phi) * ease;
    s.radius += (s.targetRadius - s.radius) * ease;

    let target = home;
    if (focus) {
      const object = root.scene.getObjectByName(focus);
      if (object) {
        object.getWorldPosition(focusTarget);
        target = focusTarget;
      }
    }
    current.lerp(target, reduced ? 1 : 1 - Math.exp(-9 * delta));

    const x = s.radius * Math.sin(s.phi) * Math.sin(s.theta);
    const y = s.radius * Math.cos(s.phi);
    const z = s.radius * Math.sin(s.phi) * Math.cos(s.theta);
    camera.position.set(current.x + x, current.y + y, current.z + z);
    camera.lookAt(current);
  });
  return null;
}

// ------------------------------------------------------------- image card

// A rounded card that shows a texture. The card floats and can be tapped to
// focus the camera on it.
export function ImageCard({
  texture,
  name,
  size = 3.4,
  position,
  index = 0,
  onTap,
  focused,
  dimmed,
  reduced,
  border = "#0e5c40",
}: {
  texture: THREE.Texture | null;
  name: string;
  size?: number;
  position: [number, number, number];
  index?: number;
  onTap: (name: string | null) => void;
  focused: string | null;
  dimmed: boolean;
  reduced: boolean;
  border?: string;
}) {
  const group = useRef<THREE.Group>(null);
  const base = useMemo(() => new THREE.Vector3(...position), [position]);
  const isFocused = focused === name;
  const opacity = dimmed && !isFocused ? 0.16 : 1;

  useFrame((root) => {
    const g = group.current;
    if (!g) {
      return;
    }
    if (!reduced) {
      const t = root.clock.elapsedTime;
      g.position.y = base.y + Math.sin(t * 0.8 + index * 1.4) * 0.07;
    } else {
      g.position.y = base.y;
    }
    g.position.x = base.x;
    g.position.z = base.z;
    const targetScale = isFocused ? 1.45 : 1;
    const current = g.scale.x;
    g.scale.setScalar(current + (targetScale - current) * 0.12);
  });

  return (
    <group ref={group} name={name} position={position}>
      <mesh
        castShadow
        receiveShadow
        onClick={(event) => {
          event.stopPropagation();
          onTap(isFocused ? null : name);
        }}
        onPointerOver={(event) => {
          event.stopPropagation();
          document.body.style.cursor = "pointer";
        }}
        onPointerOut={() => {
          document.body.style.cursor = "auto";
        }}
      >
        <boxGeometry args={[size, size, 0.06]} />
        <meshStandardMaterial color="#fdfdf8" roughness={0.85} metalness={0} transparent opacity={opacity} />
      </mesh>
      {texture && (
        <mesh position={[0, 0, 0.045]} onClick={(event) => { event.stopPropagation(); onTap(isFocused ? null : name); }}>
          <planeGeometry args={[size * 0.94, size * 0.94]} />
          <meshStandardMaterial map={texture} roughness={0.9} metalness={0} transparent opacity={opacity} />
        </mesh>
      )}
      <mesh position={[0, 0, 0.032]}>
        <planeGeometry args={[size * 0.97, size * 0.97]} />
        <meshBasicMaterial color={border} transparent opacity={0.0001} />
      </mesh>
    </group>
  );
}

// A lower third label that names the current stage inside the scene.
export function StageLabel({
  title,
  subtitle,
  position = [0, -3.6, 2.4],
}: {
  title: string;
  subtitle: string;
  position?: [number, number, number];
}) {
  const { camera } = useThree();
  const ref = useRef<THREE.Mesh>(null);
  const texture = useMemo(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 1024;
    canvas.height = 200;
    const ctx = canvas.getContext("2d");
    if (ctx) {
      ctx.clearRect(0, 0, 1024, 200);
      ctx.fillStyle = "#103932";
      ctx.font = "700 74px Microsoft YaHei, sans-serif";
      ctx.fillText(title, 24, 84);
      ctx.fillStyle = "#405e54";
      ctx.font = "34px Microsoft YaHei, sans-serif";
      ctx.fillText(subtitle.slice(0, 34), 26, 146);
    }
    const t = new THREE.CanvasTexture(canvas);
    t.colorSpace = THREE.SRGBColorSpace;
    return t;
  }, [title, subtitle]);
  useEffect(() => () => texture.dispose(), [texture]);
  useFrame(() => {
    if (ref.current) {
      ref.current.lookAt(camera.position);
    }
  });
  return (
    <mesh ref={ref} position={position}>
      <planeGeometry args={[6.4, 1.25]} />
      <meshBasicMaterial map={texture} transparent depthTest={false} />
    </mesh>
  );
}

export { THREE };
