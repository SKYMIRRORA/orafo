const stills: Record<string, string> = {
  "female-relation": "/script-setter/female.jpg",
  "male-rule": "/script-setter/male.jpg",
  guofeng: "/script-setter/guofeng.jpg",
  suspense: "/script-setter/suspense.jpg",
  urban: "/script-setter/urban.jpg",
  ad: "/script-setter/ad.jpg",
  film: "/script-setter/film.jpg",
};

export function SetterScene({ id, crop }: { id: string; crop: "card" | "circle" | "face" }) {
  return <img className={`script-still is-${crop}`} src={stills[id] ?? stills.guofeng} alt="" />;
}
