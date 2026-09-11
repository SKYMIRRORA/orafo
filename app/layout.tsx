import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "ORAFO · 你的影像创作空间",
  description: "从灵感到分镜，和 AI 创作团队一起，将想象变成下一部作品。",
  other: {
    "codex-preview": "development",
  },
  icons: {
    icon: "/favicon.svg",
    shortcut: "/favicon.svg",
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="zh-CN" className="dark">
      <body className="antialiased">{children}</body>
    </html>
  );
}

