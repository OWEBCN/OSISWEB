import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "OWEB",
  description: "Platform informasi dan pengelolaan OSIS.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="id">
      <body>{children}</body>
    </html>
  );
}
