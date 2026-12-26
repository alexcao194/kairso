"use client";

import { use } from "react";
import { ProfileScreen } from "@/components/profile/ProfileScreen";

export default function MemberProfilePage({ params }: { params: Promise<{ memberId: string }> }) {
  const { memberId } = use(params);
  return <ProfileScreen key={memberId} memberId={memberId} />;
}
