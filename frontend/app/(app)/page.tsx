import { redirect } from "next/navigation";

// proxy.ts redirects "/" by the visitor's country; this is only a fallback.
export default function Home() {
  redirect("/en");
}
