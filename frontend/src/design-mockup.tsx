type MockupItem = { title: string; detail: string };

export type Mockup = {
  headline: string;
  intro: string;
  cta: string;
  accent: 'indigo' | 'teal' | 'blue' | 'amber';
  highlights: MockupItem[] | null;
  columns: string[] | null;
  rows: string[][] | null;
  faq: MockupItem[] | null;
  disclosure: string;
};

export type PreviewDevice = 'desktop' | 'tablet' | 'mobile';

export function DesignMockup({ name, spec, device }: { name: string; spec: Mockup; device: PreviewDevice }) {
  return <div className="preview-shell">
    <article className="mockup-page" data-accent={spec.accent} data-device={device} aria-label="Mockup thiết kế">
      <header className="mockup-brand">{name}</header>
      <section className="mockup-hero">
        <h2>{spec.headline}</h2>
        <p>{spec.intro}</p>
        <span className="mockup-cta">{spec.cta}</span>
        {spec.disclosure && <p className="mockup-disclosure">{spec.disclosure}</p>}
      </section>
      <div className="mockup-content">
        {!!spec.highlights?.length && <ul className="mockup-highlights">
          {spec.highlights.map((item, index) => <li key={index}><h3>{item.title}</h3><p>{item.detail}</p></li>)}
        </ul>}
        {!!spec.rows?.length && <div className="table-wrap" tabIndex={0} aria-label="Cuộn bảng so sánh">
          <table>
            <caption className="sr-only">Bảng so sánh</caption>
            <thead><tr>{spec.columns?.map((column, index) => <th scope="col" key={index}>{column}</th>)}</tr></thead>
            <tbody>{spec.rows.map((row, index) => <tr key={index}>{row.map((cell, cellIndex) =>
              cellIndex === 0 ? <th scope="row" key={cellIndex}>{cell}</th> : <td key={cellIndex}>{cell}</td>)}</tr>)}</tbody>
          </table>
        </div>}
        {!!spec.faq?.length && <section className="mockup-faq">
          <h3>Câu hỏi thường gặp</h3>
          {spec.faq.map((item, index) => <details key={index}><summary>{item.title}</summary><p>{item.detail}</p></details>)}
        </section>}
      </div>
    </article>
  </div>;
}
