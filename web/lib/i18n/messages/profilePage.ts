import { defineMessages } from "../define";

export const profilePage = defineMessages({
  vi: {
    profilePage: {
      title: "Hồ sơ",
      pay: "Lương & ngân hàng",
      viewOf: (n: string) => `Xem hồ sơ của ${n}`,
      info: "Thông tin cá nhân",
      menu: "Tài khoản và cài đặt",
      notFound: "Không tìm thấy thành viên",
      notFoundDesc: "Người này không thuộc workspace hiện tại.",
      copyAccount: (n: string) => `Sao chép số tài khoản ${n}`,
      accountCopied: "Đã sao chép số tài khoản",
      push: "Thông báo đẩy",
    },
  },
  en: {
    profilePage: {
      title: "Profile",
      pay: "Pay & bank",
      viewOf: (n: string) => `View ${n}'s profile`,
      info: "Personal information",
      menu: "Account and settings",
      notFound: "Member not found",
      notFoundDesc: "This person is not in the current workspace.",
      copyAccount: (n: string) => `Copy account number ${n}`,
      accountCopied: "Account number copied",
      push: "Push notifications",
    },
  },
});
