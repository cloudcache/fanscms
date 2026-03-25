'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { Crown, ChevronDown } from 'lucide-react';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import PricingCard from '@/components/PricingCard';
import { api } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import type { SubscriptionProduct, UserAccessInfo, ApiResponse } from '@/types';

const FAQ_ITEMS = [
  {
    q: '订阅后可以退款吗？',
    a: '订阅后 7 天内如未使用付费内容，可申请全额退款。超过 7 天将不再支持退款。',
  },
  {
    q: '一次性购买和订阅有什么区别？',
    a: '订阅会按月/年自动续费，到期前可随时取消。一次性购买则在有效期内享受权益，到期后需重新购买。',
  },
  {
    q: '可以随时升级或降级方案吗？',
    a: '可以随时升级方案，差价将按剩余天数折算。降级将在当前周期结束后生效。',
  },
  {
    q: '支持哪些支付方式？',
    a: '目前支持 Stripe 信用卡/借记卡支付，后续将支持更多支付方式。',
  },
];

export default function PricingPage() {
  const router = useRouter();
  const { isLoggedIn, isLoading: authLoading } = useAuth();
  const [products, setProducts] = useState<SubscriptionProduct[]>([]);
  const [access, setAccess] = useState<UserAccessInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [subscribing, setSubscribing] = useState<number | null>(null);
  const [openFaq, setOpenFaq] = useState<number | null>(null);

  useEffect(() => {
    async function fetchData() {
      try {
        const res = await api.getProducts() as ApiResponse<SubscriptionProduct[]>;
        const activeProducts = (res.data || []).filter((p) => p.status === 'active');
        setProducts(activeProducts);

        if (isLoggedIn) {
          try {
            const accessRes = await api.getMyAccess() as ApiResponse<UserAccessInfo>;
            setAccess(accessRes.data);
          } catch {
            // Not subscribed
          }
        }
      } catch (err) {
        console.error('Failed to load products:', err);
      } finally {
        setLoading(false);
      }
    }

    if (!authLoading) {
      fetchData();
    }
  }, [isLoggedIn, authLoading]);

  const handleSubscribe = async (product: SubscriptionProduct) => {
    if (!isLoggedIn) {
      router.push('/login');
      return;
    }

    setSubscribing(product.id);
    try {
      const res = await api.createOrder(product.id, 'stripe') as ApiResponse<{ id: number; order_no: string }>;
      const order = res.data;
      router.push(`/pricing/success?order_no=${order.order_no}&product=${encodeURIComponent(product.name)}&price=${product.price}&currency=${product.currency}`);
    } catch (err: any) {
      alert(err.message || '订阅失败，请稍后重试');
    } finally {
      setSubscribing(null);
    }
  };

  const isCurrentPlan = (product: SubscriptionProduct) => {
    if (!access) return false;
    return access.tier === product.tier && (access.has_recurring || access.has_one_time);
  };

  // Determine which card to highlight as "popular" (prefer gold tier)
  const popularIndex = products.findIndex((p) => p.tier === 'gold');
  const popularProductId = popularIndex >= 0 ? products[popularIndex].id : (products.length >= 2 ? products[Math.floor(products.length / 2)].id : -1);

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />

      <main className="flex-1 pt-14">
        {/* Hero Section */}
        <section className="relative overflow-hidden">
          <div className="absolute inset-0 bg-gradient-to-b from-bg-secondary to-bg" />
          <div className="relative max-w-4xl mx-auto px-4 pt-16 pb-12 text-center">
            <div className="inline-flex items-center gap-2 rounded-full bg-primary/10 px-4 py-1.5 text-sm font-medium text-primary mb-6">
              <Crown className="w-4 h-4" />
              会员计划
            </div>
            <h1 className="text-4xl sm:text-5xl font-extrabold text-text tracking-tight mb-4">
              成为会员
            </h1>
            <p className="text-lg text-text-secondary max-w-2xl mx-auto leading-relaxed">
              解锁全部优质内容，获得专属权益与更好的阅读体验。选择适合你的方案，开始你的深度阅读之旅。
            </p>
          </div>
        </section>

        {/* Pricing Cards */}
        <section className="max-w-6xl mx-auto px-4 pb-20">
          {loading ? (
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6 lg:gap-8">
              {[1, 2, 3].map((i) => (
                <div key={i} className="rounded-2xl border border-border p-8 animate-pulse">
                  <div className="h-6 w-16 bg-bg-tertiary rounded-full mb-4" />
                  <div className="h-7 w-32 bg-bg-tertiary rounded mb-2" />
                  <div className="h-10 w-24 bg-bg-tertiary rounded mb-4" />
                  <div className="h-4 w-full bg-bg-tertiary rounded mb-6" />
                  <div className="space-y-3">
                    {[1, 2, 3, 4].map((j) => (
                      <div key={j} className="h-4 w-3/4 bg-bg-tertiary rounded" />
                    ))}
                  </div>
                  <div className="h-12 w-full bg-bg-tertiary rounded-full mt-8" />
                </div>
              ))}
            </div>
          ) : products.length === 0 ? (
            <div className="text-center py-16">
              <p className="text-text-secondary text-lg">暂无可用的订阅方案</p>
            </div>
          ) : (
            <div className={`grid gap-6 lg:gap-8 ${
              products.length === 1
                ? 'grid-cols-1 max-w-md mx-auto'
                : products.length === 2
                  ? 'grid-cols-1 md:grid-cols-2 max-w-3xl mx-auto'
                  : 'grid-cols-1 md:grid-cols-2 lg:grid-cols-3'
            }`}>
              {products.map((product) => (
                <PricingCard
                  key={product.id}
                  product={product}
                  isCurrentPlan={isCurrentPlan(product)}
                  isPopular={product.id === popularProductId}
                  onSubscribe={() => handleSubscribe(product)}
                />
              ))}
            </div>
          )}
        </section>

        {/* FAQ Section */}
        <section className="max-w-3xl mx-auto px-4 pb-20">
          <h2 className="text-2xl font-bold text-text text-center mb-8">常见问题</h2>
          <div className="space-y-3">
            {FAQ_ITEMS.map((item, index) => (
              <div
                key={index}
                className="border border-border rounded-xl overflow-hidden transition-colors"
              >
                <button
                  onClick={() => setOpenFaq(openFaq === index ? null : index)}
                  className="w-full flex items-center justify-between px-6 py-4 text-left cursor-pointer hover:bg-bg-secondary transition-colors"
                >
                  <span className="text-sm font-medium text-text">{item.q}</span>
                  <ChevronDown
                    className={`w-4 h-4 text-text-muted shrink-0 ml-4 transition-transform duration-200 ${
                      openFaq === index ? 'rotate-180' : ''
                    }`}
                  />
                </button>
                <div
                  className={`overflow-hidden transition-all duration-200 ${
                    openFaq === index ? 'max-h-40' : 'max-h-0'
                  }`}
                >
                  <p className="px-6 pb-4 text-sm text-text-secondary leading-relaxed">
                    {item.a}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </section>
      </main>

      <Footer />
    </div>
  );
}
