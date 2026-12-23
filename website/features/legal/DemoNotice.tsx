import legalText from "@/lib/content/legal/zh-TW.json";

interface DemoNoticeProps {
	topic?: string;
}

const text = legalText.demoNotice;

function List({ items }: { items: string[] }) {
	return (
		<ul>
			{items.map((item) => (
				<li key={item}>{item}</li>
			))}
		</ul>
	);
}

export default function DemoNotice({ topic }: DemoNoticeProps) {
	return (
		<>
			<p>{text.intro}</p>
			<List items={text.basics} />
			<p>{text.storedHeading}</p>
			<List items={text.stored} />
			<p>{text.thirdPartyHeading}</p>
			<List items={text.thirdParties} />
			{topic ? <p>{text.disclaimer.replace("{topic}", topic)}</p> : null}
			<p>{text.operator}</p>
		</>
	);
}
