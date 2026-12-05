import React from 'react';

interface IconProps {
  className?: string;
}

function Frame({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span className={`icon-frame ${className || ''}`} aria-hidden="true">
      <svg
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        {children}
      </svg>
    </span>
  );
}

export function PlusIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 5v14M5 12h14" />
    </Frame>
  );
}

export function PauseIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M9 5v14M15 5v14" />
    </Frame>
  );
}

export function PlayIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M7 5l12 7-12 7V5z" />
    </Frame>
  );
}

export function RefreshIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M20 12a8 8 0 1 1-2.34-5.66L20 8.5M20 4v4.5h-4.5" />
    </Frame>
  );
}

export function SendIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 19V5M5 12l7-7 7 7" />
    </Frame>
  );
}

export function GlobeIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M3.6 9h16.8M3.6 15h16.8M12 3a13 13 0 0 1 0 18M12 3a13 13 0 0 0 0 18" />
    </Frame>
  );
}

export function AlertIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 8v5M12 16.5h.01" />
    </Frame>
  );
}

export function PanelRightIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="M15 4v16" />
    </Frame>
  );
}

export function CopyIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </Frame>
  );
}

export function CheckIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M5 13l4 4L19 7" />
    </Frame>
  );
}

export function FolderIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z" />
    </Frame>
  );
}

export function LayersIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 3L3 8l9 5 9-5-9-5zM3 13l9 5 9-5M3 17l9 5 9-5" />
    </Frame>
  );
}
