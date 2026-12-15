import logo from "@/assets/logo.png";
import { BuyButton } from "@/components/buy-button";
import { AppleIcon } from "@/components/ui/apple-icon";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { YoutubeVideo } from "@/components/youtube-video";
import { siteConfig } from "@/lib/site-config";
import { Check, Shield, Star, Zap } from "lucide-react";
import Image from "next/image";
import Link from "next/link";

async function getLatestRelease() {
  try {
    const res = await fetch("https://api.github.com/repos/moinulmoin/cutclip/releases/latest", {
      next: { revalidate: 3600 } // Cache for 1 hour
    });

    if (!res.ok) throw new Error("Failed to fetch");

    const release = await res.json();
    const dmg = release.assets?.find((a: any) => a.name.endsWith(".dmg"));

    return dmg?.browser_download_url || `https://github.com/moinulmoin/cutclip/releases/latest`;
  } catch {
    return process.env.NEXT_PUBLIC_APP_DOWNLOAD_URL || "https://github.com/moinulmoin/cutclip/releases/latest";
  }
}

export default async function Home() {
  const downloadUrl = await getLatestRelease();

  const structuredData = {
    "@context": "https://schema.org",
    "@type": "SoftwareApplication",
    name: siteConfig.name,
    applicationCategory: "MultimediaApplication",
    applicationSubCategory: "Video Editor",
    operatingSystem: "macOS",
    description: siteConfig.description,
    url: siteConfig.url,
    downloadUrl: downloadUrl,
  author: {
    "@type": "Person",
    name: siteConfig.author
  },
  offers: [
    {
      "@type": "Offer",
      price: "0",
      priceCurrency: "USD",
      category: "Free Trial",
      description: "5 clips total with all features included"
    },
    {
      "@type": "Offer",
      price: "4.99",
      priceCurrency: "USD",
      category: "Pro License",
      description: "Unlimited clips with email support"
    }
  ],
  featureList: [
    "One-Click Setup",
    "Native Performance",
    "100% Private",
    "Unlimited clips (Pro)",
    "Email support (Pro)",
    "Future updates included (Pro)"
  ],
  screenshot: `${siteConfig.url}/demo.png`,
  // Remove fake ratings until we have real data
  // aggregateRating: {
  //   "@type": "AggregateRating",
  //   ratingValue: "4.9",
  //   ratingCount: "5000"
  // }
  };

  return (
    <>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(structuredData) }}
      ></script>
      <div className="min-h-screen bg-gradient-to-br from-background to-muted/30">
        {/* Hero Section */}
        <div className="container mx-auto px-4 py-16 text-center">
          <div className="flex items-center justify-center gap-3 mb-8">
            <Image src={logo} alt="CutClip" width={60} height={60} className="float" />
            <h1 className="text-4xl font-bold tracking-tight">CutClip</h1>
          </div>

          <h2 className="text-4xl md:text-6xl font-bold mb-6 bg-gradient-to-r from-primary to-primary/60 bg-clip-text text-transparent text-balance leading-tight tracking-tight">
            Turn YouTube Videos Into Viral Clips
          </h2>

          <p className="text-xl text-muted-foreground mb-10 max-w-2xl mx-auto text-balance leading-relaxed">
            No editing skills needed. Just paste a YouTube link and get clips in seconds.
          </p>

          {/* Social Proof Numbers */}
          {/* <div className="flex items-center justify-center gap-8 mb-8 text-sm">
            <div className="flex items-center gap-2">
              <Users className="h-4 w-4 text-primary" />
              <span className="font-medium">5,000+ users</span>
            </div>
            <div className="flex items-center gap-2">
              <Star className="h-4 w-4 text-primary" />
              <span className="font-medium">4.9/5 rating</span>
            </div>
            <div className="flex items-center gap-2">
              <Play className="h-4 w-4 text-primary" />
              <span className="font-medium">50,000+ clips made</span>
            </div>
          </div> */}

          <div className="flex flex-col sm:flex-row gap-4 justify-center mb-16">
            <Link href={downloadUrl} passHref>
              <Button
                size="lg"
                className="hover:scale-105 transition-transform duration-200"
                variant="outline"
              >
                <AppleIcon className="h-5 w-5" />
                Download Free
              </Button>
            </Link>
            <BuyButton className="hover:scale-105 transition-transform duration-200 shadow-lg" />
          </div>

          {/* Demo Preview */}
          <div className="max-w-4xl mx-auto mb-20">
            <div className="flex flex-col items-center justify-center">
              <div className="relative group w-full max-w-3xl">
                <YoutubeVideo videoId="bCxiPfRMMow" title="CutClip Demo" />
              </div>
              <p className="text-center text-sm text-muted-foreground mt-4 max-w-md mx-auto">
                Simple, fast, and private YouTube video clipping for macOS
              </p>
            </div>
          </div>

          {/* Testimonials - Commented out until we have real users */}
          {/* <div className="max-w-6xl mx-auto mb-20">
            <h3 className="text-2xl font-semibold mb-12">Loved by users everywhere</h3>
            Add real testimonials here when available
          </div> */}

          {/* Features Section */}
          <div className="max-w-6xl mx-auto mb-20 px-4">
            <div className="section-divider" />
            <h3 className="text-3xl font-bold mb-6 text-center">Why People Love CutClip</h3>
            <p className="text-lg text-muted-foreground mb-16 text-center">
              The fastest way from YouTube to viral clips
            </p>

            <div className="grid md:grid-cols-3 gap-12">
              <div className="text-center group">
                <div className="w-16 h-16 bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl flex items-center justify-center mx-auto mb-6 hover:scale-110 transition-transform duration-300 shadow-lg">
                  <Zap className="h-8 w-8 text-primary" />
                </div>
                <h4 className="text-lg font-bold mb-4">Clip in Seconds</h4>
                <p className="text-base text-muted-foreground leading-relaxed">
                  Install, paste YouTube link, get clips. That's it.
                </p>
              </div>

              <div className="text-center group">
                <div className="w-16 h-16 bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl flex items-center justify-center mx-auto mb-6 hover:scale-110 transition-transform duration-300 shadow-lg">
                  <AppleIcon className="h-8 w-8" />
                </div>
                <h4 className="text-lg font-bold mb-4">Native Performance</h4>
                <p className="text-base text-muted-foreground leading-relaxed">
                  Native Mac app. No browser slowdowns.
                </p>
              </div>

              <div className="text-center group">
                <div className="w-16 h-16 bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl flex items-center justify-center mx-auto mb-6 hover:scale-110 transition-transform duration-300 shadow-lg">
                  <Shield className="h-8 w-8 text-primary" />
                </div>
                <h4 className="text-lg font-bold mb-4">100% Private</h4>
                <p className="text-base text-muted-foreground leading-relaxed">
                  Your videos never leave your Mac.
                </p>
              </div>
            </div>
          </div>

          {/* What You Can Create Section */}
          <div className="max-w-4xl mx-auto mb-20 px-4">
            <div className="section-divider" />
            <h3 className="text-3xl font-bold mb-6 text-center">What Can You Make?</h3>
            <p className="text-lg text-muted-foreground mb-12 text-center">
              Turn any YouTube video into…
            </p>
            <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 gap-6">
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">Instagram Reels</span>
                <span className="text-xs text-muted-foreground mt-1">Vertical, 30-60s</span>
              </div>
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">YouTube Shorts</span>
                <span className="text-xs text-muted-foreground mt-1">Vertical, under 60s</span>
              </div>
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">Social Highlights</span>
                <span className="text-xs text-muted-foreground mt-1">Podcasts, vlogs, more</span>
              </div>
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">Tutorial Snippets</span>
                <span className="text-xs text-muted-foreground mt-1">Lessons, how-tos</span>
              </div>
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">Marketing Clips</span>
                <span className="text-xs text-muted-foreground mt-1">Promos, demos</span>
              </div>
              <div className="flex flex-col items-center bg-gradient-to-br from-primary/15 to-primary/5 rounded-2xl p-6 shadow-lg hover:scale-105 transition-transform duration-200">
                <Check className="h-6 w-6 text-primary mb-2" />
                <span className="font-semibold">Gaming Highlights</span>
                <span className="text-xs text-muted-foreground mt-1">Epic & funny moments</span>
              </div>
            </div>
          </div>

          {/* Pricing */}
          <div className="max-w-4xl mx-auto mb-16 px-4">
            <div className="section-divider" />
            <h2 className="text-4xl font-bold mb-6 text-center">One Price, Forever Yours</h2>
            <p className="text-lg text-muted-foreground text-center">
              Pay once, use forever. No subscriptions or hidden fees.
            </p>

            {/* Price Comparison */}
            <div className="py-4">
              <div className="bg-muted/30 rounded-lg px-4 py-3">
                <p className="text-center">
                  💰 Others charge $120+/year. <span className="font-bold text-primary">CutClip is $4.99 once – save over 95%!</span>
                </p>
              </div>
            </div>

            <div className="grid md:grid-cols-2 gap-6 max-w-2xl mx-auto">
              {/* Free Tier */}
              <Card className="relative hover:shadow-lg hover:scale-[1.02] transition-all duration-300">
                <CardHeader className="text-center pb-4">
                  <Badge variant="secondary" className="w-fit mx-auto mb-2">
                    Free
                  </Badge>
                  <CardTitle className="text-3xl">$0</CardTitle>
                  <CardDescription>Try it risk-free</CardDescription>
                </CardHeader>
                <CardContent className="text-center">
                  <div className="space-y-3 mb-6">
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">5 clips</span>
                    </div>
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">All features included</span>
                    </div>
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">No watermarks</span>
                    </div>
                  </div>
                  <Link href={downloadUrl} passHref>
                    <Button variant="outline" size="lg">
                      <AppleIcon />
                      Download Free
                    </Button>
                  </Link>
                </CardContent>
              </Card>

              {/* Personal License */}
              <Card className="relative border-primary border-2 hover:shadow-xl hover:shadow-primary/10 hover:scale-[1.02] transition-all duration-300">
                <div className="absolute -top-3 left-1/2 transform -translate-x-1/2 flex flex-col items-center gap-1">
                  <Badge className="bg-destructive text-xs font-semibold px-3 py-1">50% OFF – Limited Time</Badge>
                </div>
                <CardHeader className="text-center pb-4">
                  <Badge variant="default" className="w-fit mx-auto mb-2">
                    Pro
                  </Badge>
                  <CardTitle className="text-3xl flex flex-col items-center gap-1">
                    <span>
                      <span className="line-through text-muted-foreground text-xl mr-2">$9.99</span>
                      <span className="text-primary font-bold">$4.99</span>
                    </span>
                  </CardTitle>
                  <CardDescription>Lifetime access • Save $115+ yearly</CardDescription>
                </CardHeader>
                <CardContent className="text-center">
                  <div className="space-y-3 mb-6">
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">Unlimited clips forever</span>
                    </div>
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">Email support</span>
                    </div>
                    <div className="flex items-center justify-center gap-2">
                      <Check className="h-4 w-4 text-primary" />
                      <span className="text-sm">All future updates</span>
                    </div>
                  </div>
                  <BuyButton />
                </CardContent>
              </Card>
            </div>
          </div>

          {/* Final CTA */}
          <div className="bg-gradient-to-br from-primary/5 to-background rounded-3xl p-12 max-w-4xl mx-auto text-center border border-border/20 shadow-xl">
            <h3 className="text-3xl font-bold mb-6">Ready to go viral?</h3>
            <p className="text-lg text-muted-foreground mb-8 max-w-2xl mx-auto leading-relaxed">
              Stop wasting hours editing. Start making viral clips in seconds.
            </p>
            <Link href={downloadUrl} passHref>
              <Button
                size="lg"
                className="text-lg px-10 py-4 hover:scale-105 transition-transform duration-200 shadow-lg"
              >
                <AppleIcon className="h-6 w-6" />
                Download CutClip Now
              </Button>
            </Link>
            <p className="text-xs text-muted-foreground mt-4">
              macOS 14 or later • Free to try • No subscription required
            </p>
          </div>
        </div>
      </div>

      <footer className="bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/60 border-t border-border/50">
        <div className="container mx-auto px-4 py-16">
          <div className="flex flex-col items-center text-center space-y-8">
            {/* Brand */}
            <div>
              <div className="flex items-center justify-center gap-3 mb-4">
                <Image src={logo} alt="CutClip" width={40} height={40} />
                <h3 className="text-xl font-bold">CutClip</h3>
              </div>
              <p className="text-muted-foreground text-base mb-6 max-w-md leading-relaxed">
                The native macOS app that turns any YouTube video into viral clips in seconds. Just $4.99 once – no yearly subscriptions.
              </p>
              <div className="flex justify-center">
              <a href="https://github.com/moinulmoin/cutclip" target="_blank" rel="noopener noreferrer">
                <Button
                  size="lg"
                  className="hover:scale-105 transition-transform duration-200 shadow-lg"
                >
                  <Star /> on GitHub
                </Button>
              </a>
            </div>
            </div>

            {/* Support Links */}
            <div className="flex flex-wrap justify-center gap-6 text-sm">
              <Link href="mailto:contact@moinulmoin.com?subject=CutClip Support" passHref>
                <Button
                  variant="link"
                  size="sm"
                  className="h-auto p-0 text-muted-foreground hover:text-foreground"
                >
                  Support
                </Button>
              </Link>
              <Link href="/privacy" passHref>
                <Button
                  variant="link"
                  size="sm"
                  className="h-auto p-0 text-muted-foreground hover:text-foreground"
                >
                  Privacy Policy
                </Button>
              </Link>
              <Link href="/terms" passHref>
                <Button
                  variant="link"
                  size="sm"
                  className="h-auto p-0 text-muted-foreground hover:text-foreground"
                >
                  Terms of Service
                </Button>
              </Link>
            </div>

            {/* Personal Message */}
            <p className="text-sm text-muted-foreground">
              Built with ❤️ by <a href="https://moinulmoin.com" target="_blank" rel="noopener noreferrer" className=" hover:underline underline-offset-4 font-medium hover:text-primary">Moinul Moin</a> - developer who loves creating tools that make life easier.
            </p>
          </div>
        </div>
      </footer>
    </>
  );
}
