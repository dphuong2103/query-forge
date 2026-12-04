import Link from "next/link";

export default function NotFoundPage() {
  return (
    <div className="min-h-screen bg-editorial-paper text-editorial-ink flex flex-col items-center justify-center px-6 text-center gap-4">
      <span className="kicker">404</span>
      <h1 className="font-serif text-[34px] leading-tight font-medium">
        Không tìm thấy trang
      </h1>
      <p className="text-[16px] leading-7 text-editorial-secondary max-w-md">
        Bài hướng dẫn có thể chưa được xuất bản hoặc đường dẫn đã thay đổi.
      </p>
      <Link
        href="/"
        className="mt-2 bg-editorial-accent text-editorial-paper px-5 py-2.5 text-[14px] font-medium hover:opacity-90 transition-opacity"
      >
        Quay về trang chủ
      </Link>
    </div>
  );
}
