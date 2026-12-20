import React from 'react';

interface IconProps {
  className?: string;
  size?: number;
}

function Frame({
  children,
  className,
  size = 18,
}: {
  children: React.ReactNode;
  className?: string;
  size?: number;
}) {
  return (
    <span className={`icon-frame ${className || ''}`} aria-hidden="true">
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.65"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        {children}
      </svg>
    </span>
  );
}

export function ChatIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z" />
    </Frame>
  );
}

export function TasksIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <rect x="3" y="4" width="18" height="16" rx="2.5" />
      <path d="M8 10l2 2 4-4" />
      <path d="M8 15h8" />
    </Frame>
  );
}

export function UsersIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="3.5" />
      <path d="M22 21v-2a4 4 0 0 0-3-3.87" />
      <path d="M16 3.13a3.5 3.5 0 0 1 0 6.75" />
    </Frame>
  );
}

export function PinNoteIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
      <path d="M9 13h6M9 17h4" />
    </Frame>
  );
}

export function TerminalIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <rect x="3" y="4" width="18" height="16" rx="2.5" />
      <path d="M7 9l3 3-3 3" />
      <path d="M12.5 15h4.5" />
    </Frame>
  );
}

export function SearchIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="11" cy="11" r="7" />
      <path d="M20 20l-3.5-3.5" />
    </Frame>
  );
}

export function MoreIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="5" cy="12" r="1.4" fill="currentColor" stroke="none" />
      <circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none" />
      <circle cx="19" cy="12" r="1.4" fill="currentColor" stroke="none" />
    </Frame>
  );
}

export function PlusIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 5v14M5 12h14" />
    </Frame>
  );
}

export function XIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M6 6l12 12M18 6L6 18" />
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

export function BranchIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="6" cy="6" r="2.5" />
      <circle cx="18" cy="8" r="2.5" />
      <circle cx="6" cy="18" r="2.5" />
      <path d="M6 8.5v7M18 10.5c0 3.5-2.5 5-6 5H8.5" />
    </Frame>
  );
}

export function EditIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" />
    </Frame>
  );
}

export function ArchiveIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <rect x="3" y="4" width="18" height="4" rx="1" />
      <path d="M5 8v10a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8" />
      <path d="M10 12h4" />
    </Frame>
  );
}

export function TrashIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M3 6h18" />
      <path d="M8 6V4h8v2" />
      <path d="M6 6l1 14a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-14" />
    </Frame>
  );
}

export function ChevronDownIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M6 9l6 6 6-6" />
    </Frame>
  );
}

export function SendPlaneIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M22 2L11 13" />
      <path d="M22 2l-7 20-4-9-9-4 20-7z" />
    </Frame>
  );
}

export function ArrowUpIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M12 19V5" />
      <path d="M6 11l6-6 6 6" />
    </Frame>
  );
}

export function SunIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
    </Frame>
  );
}

export function MoonIcon(props: IconProps) {
  return (
    <Frame {...props}>
      <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
    </Frame>
  );
}
