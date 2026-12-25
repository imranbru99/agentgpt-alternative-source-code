package goal

// Sample is a ready-made page to start from.
type Sample struct {
	Key, Slug, Name, About string
	Snapshot
}

const (
	frontsCSV = `Front,Price per place (EUR),Weeks (week),Surface
Laminate white,310,5,wipe clean
Laminate oak look,335,5,wipe clean
Painted ash,455,8,repaint possible
Solid oak,590,10,oil once a year
`
	worktopsCSV = `Worktop,Price (EUR/m2),Care
Laminate,115,wipe clean
Beech wood,190,oil twice a year
Compact board,265,wipe clean
Granite,410,seal once a year
`
	appliancesCSV = `Appliance,Price (EUR)
Oven,540
Induction hob,620
Hood,390
Dishwasher,710
Fridge with freezer,880
`
	deliveryCSV = `From (km),Price (EUR)
0,0
15,65
40,120
80,240
`
	coursesCSV = `Course,Level,Length (day),Price (EUR),First day,Weekend,Places (person),You make
First cuts,beginner,1,95,2027-02-06,yes,8,a small shelf
Boxes and joints,beginner,2,180,2027-02-20,yes,8,a box with finger joints
Hand planes,beginner,1,110,2027-03-03,no,6,a flat board
Dovetails,some practice,2,210,2027-03-13,yes,6,a drawer
Chair repair,some practice,3,290,2027-04-07,no,6,your own chair
Bent wood,experienced,3,340,2027-04-23,yes,5,a coat stand
Router week,experienced,5,520,2027-05-10,no,5,a cabinet door
`
	feesCSV = `Area from (m2),Fee (EUR)
0,60
20,145
40,310
`
)

func samples(company string) []Sample {
	k := Fresh("Plan my kitchen", company)
	k.Intro = "Tell us what you have in mind. In about two minutes you get a plan with a price range, a checklist and the next step."
	k.Job = "Plan a new kitchen from " + company + " and estimate what it costs."
	k.Decline = "We only plan new kitchens here. For repairs, garden rooms or anything else, a colleague is glad to help."
	k.Goals = []Goal{
		{Key: "new_kitchen", Label: "Plan a new kitchen", Words: []string{"we need a new kitchen", "fitted kitchen for our flat", "kitchen with fronts and worktop", "replace our old kitchen", "design a kitchen", "what does a kitchen cost", "price for a kitchen"}},
		{Key: "island_kitchen", Label: "Plan a kitchen with an island", Words: []string{"kitchen with a cooking island", "open kitchen with island"}, Set: map[string]string{"shape": "island"}},
	}
	k.Not = []string{"repair a drawer", "broken hinge", "clean my kitchen", "sell my old kitchen", "job application", "kitchen recipe"}
	k.Steps = []Step{
		{Key: "measure", Title: "Measure the room", Finding: "Room for {places} cabinets on {wall} of wall."},
		{Key: "surfaces", Title: "Choose fronts and worktop"},
		{Key: "devices", Title: "Add appliances"},
		{Key: "service", Title: "Delivery and fitting"},
		{Key: "cost", Title: "Work out the cost"},
	}
	k.Questions = []Question{
		{Key: "shape", Step: "measure", Label: "Which shape fits your room?", Kind: "choice", Options: []Option{{"line", "Along one wall"}, {"corner", "Around a corner"}, {"island", "With an island"}}},
		{Key: "wall", Step: "measure", Label: "How long are the walls with cabinets, all together?", Help: "Measure along the floor. A rough length is enough for now.", Kind: "number", Unit: "cm", Min: "120", Max: "1500"},
		{Key: "front", Step: "surfaces", Label: "Which fronts do you like?", Kind: "choice", From: "fronts.front"},
		{Key: "worktop", Step: "surfaces", Label: "Which worktop?", Kind: "choice", From: "worktops.worktop"},
		{Key: "devices_wanted", Step: "devices", Label: "Which appliances do you need?", Kind: "many", From: "appliances.appliance"},
		{Key: "distance", Step: "service", Label: "How far do you live from our workshop?", Kind: "number", Unit: "km", Min: "0", Max: "200"},
		{Key: "fitting", Step: "service", Label: "Should we fit the kitchen for you?", Kind: "yesno"},
		{Key: "floor", Step: "service", Label: "On which floor is the kitchen?", Kind: "number", Min: "0", Max: "30", When: "fitting = yes", Help: "Write 0 for the ground floor."},
	}
	k.Sums = []Sum{
		{Key: "places", Step: "measure", Label: "Cabinet places", Expr: "up(wall, 60 cm) / 60 cm", Show: true},
		{Key: "cabinets", Step: "cost", Label: "Cabinets with fronts", Expr: "places * lookup(fronts.price_per_place, fronts.front = front)", Unit: "EUR", Decimals: 2, Show: true},
		{Key: "worktop_cost", Step: "cost", Label: "Worktop", Expr: "round((wall + if(shape = \"island\", 180 cm, 0 cm)) * 62 cm * lookup(worktops.price, worktops.worktop = worktop), 0.01 EUR)", Unit: "EUR", Decimals: 2, Show: true},
		{Key: "devices_cost", Step: "cost", Label: "Appliances", Expr: "sum(appliances.price, has(devices_wanted, appliances.appliance))", Unit: "EUR", Decimals: 2, Show: true},
		{Key: "delivery_cost", Step: "cost", Label: "Delivery", Expr: "tier(delivery.price, delivery.from, distance)", Unit: "EUR", Decimals: 2},
		{Key: "fitting_cost", Step: "cost", Label: "Fitting", Expr: "places * 1.5 h * 62 EUR/h + if(floor > 2, 90 EUR, 0 EUR)", Unit: "EUR", Decimals: 2},
		{Key: "middle", Step: "cost", Label: "Sum of all positions", Expr: "cabinets + worktop_cost + devices_cost + delivery_cost + default(fitting_cost, 0 EUR)", Unit: "EUR", Decimals: 2},
		{Key: "low", Step: "cost", Label: "Lower end", Expr: "round(middle * 95%, 10 EUR)", Unit: "EUR"},
		{Key: "high", Step: "cost", Label: "Upper end", Expr: "round(middle * 115%, 10 EUR)", Unit: "EUR"},
		{Key: "weeks", Step: "cost", Label: "Time to build", Expr: "lookup(fronts.weeks, fronts.front = front)", Unit: "week"},
	}
	k.Parts = []Part{
		{Key: "price", Kind: "estimate", Title: "What it will cost", Source: "price_notes", Low: "low", High: "high", Lines: []Line{
			{Text: "{places} cabinets, fronts in {front}", Value: "cabinets"}, {Text: "Worktop, {worktop}", Value: "worktop_cost"}, {Text: "Appliances: {devices_wanted}", Value: "devices_cost", When: "count(devices_wanted) > 0"},
			{Text: "Delivery over {distance}", Value: "delivery_cost"}, {Text: "Fitting by our own people", Value: "fitting_cost", When: "fitting = yes"}}},
		{Key: "care", Kind: "wording", Title: "Living with your choice", Ask: "Explain what the chosen front and worktop mean for daily use and care. Mention only the chosen materials.", Materials: []string{"surfaces"}, Source: "surfaces", Fallback: "You chose {front} with {worktop}. How to care for both is described in our notes on surfaces."},
		{Key: "before", Kind: "checklist", Title: "Before we measure", Lines: []Line{
			{Text: "Take photos of the walls, with sockets and pipes.", Source: "visit"}, {Text: "Clear the walls where the cabinets will stand.", Source: "visit"},
			{Text: "Ask your landlord if you rent the flat.", Source: "visit"}, {Text: "Find out whether the lift takes parts of 230 cm.", When: "floor > 2", Source: "visit"}, {Text: "Plan {weeks} from the order to delivery."}}},
		{Key: "next_step", Kind: "next", Title: "Your next step", Button: "Write to the workshop", Link: "mailto:kitchens@pell-harrow.example", Lines: []Line{{Text: "Bring this page to our showroom, or let us call you. Measuring at your home is free of charge.", Source: "visit"}}},
	}
	k.Examples = []Example{
		{Key: "family", Name: "Family with an island", Goal: "We want an open kitchen with island", Want: "fits", Answers: map[string]string{"wall": "410", "front": "Painted ash", "worktop": "Granite", "devices_wanted": "Oven; Induction hob; Dishwasher", "distance": "22", "fitting": "yes", "floor": "0"},
			Expect: []string{"places = 7", "cabinets = 3185 EUR", "worktop_cost = 1499.78 EUR", "devices_cost = 1870 EUR", "delivery_cost = 65 EUR", "fitting_cost = 651 EUR", "low = 6910 EUR", "high = 8360 EUR", "shown(\"care\")"}},
		{Key: "flat", Name: "Small flat, own fitting", Goal: "what does a kitchen cost for my flat", Want: "fits", Answers: map[string]string{"shape": "line", "wall": "240", "front": "Laminate white", "worktop": "Laminate", "devices_wanted": "-", "distance": "3", "fitting": "no"},
			Expect: []string{"places = 4", "devices_cost = 0 EUR", "middle = 1411.12 EUR", "not answered(fitting_cost)"}},
		{Key: "top_floor", Name: "Fourth floor", Goal: "Plan a new kitchen", Want: "fits", Answers: map[string]string{"shape": "corner", "wall": "360", "front": "Solid oak", "worktop": "Beech wood", "devices_wanted": "Hood", "distance": "80", "fitting": "yes", "floor": "4"},
			Expect: []string{"delivery_cost = 240 EUR", "fitting_cost = 648 EUR", "weeks = 10 week"}},
		{Key: "hinge", Name: "Somebody with a broken hinge", Goal: "The hinge of my cupboard is broken", Want: "declined"},
	}
	kitchen := Sample{Key: "kitchen", Slug: "plan-my-kitchen", Name: "Plan my kitchen", About: "A price range from your own tables, a checklist and an appointment.", Snapshot: Snapshot{Def: k,
		Tables: []RawTable{{"fronts", "Fronts 2027", frontsCSV}, {"worktops", "Worktops 2027", worktopsCSV}, {"appliances", "Appliances 2027", appliancesCSV}, {"delivery", "Delivery", deliveryCSV}},
		Materials: []Material{
			{"surfaces", "Notes on surfaces", "Laminate fronts are wiped with a damp cloth and need no other care.\nPainted ash fronts show the grain of the wood. Scratches can be repainted.\nSolid oak fronts are oiled once a year. Water should not stand on oak.\nA laminate worktop does not stand hot pots.\nA beech wood worktop is oiled twice a year. Stains can be sanded out.\nA compact board worktop is wiped clean and needs no oil.\nA granite worktop takes hot pots. It is sealed once a year.", ""},
			{"visit", "How a measuring visit goes", "We measure at your home free of charge. The visit takes about an hour. Please have photos of sockets and pipes ready and clear the walls. Tenants need the consent of their landlord before we fit anything. Parts can be up to 230 cm long.", ""},
			{"price_notes", "How we give prices", "A price range is an estimate from the lengths you give. It reaches from 5% below to 15% above the sum of the positions. The offer after the measuring visit is binding for six weeks.", ""},
		}}}

	c := Fresh("Which course fits me?", company)
	c.Look = Look{Accent: "#b3261e", Paper: "#fffdf9", Ink: "#2a1712", Round: 2}
	c.Intro = "Five short questions, then you see the woodworking courses that suit you."
	c.Job = "Find a woodworking course that suits your experience and your time."
	c.Decline = "This page only knows our woodworking courses."
	c.Langs = []string{"en", "de"}
	c.Goals = []Goal{{Key: "find_course", Label: "Find a woodworking course", Words: []string{"which course fits me", "learn woodworking", "a weekend class", "learn to make a box", "course as a present", "beginner course", "Kurs finden", "Holz bearbeiten lernen", "Wochenendkurs", "Kurs verschenken"}}}
	c.Not = []string{"cooking course", "online course", "apprenticeship", "teach a course for you", "Ausbildung"}
	c.Steps = []Step{{Key: "you", Title: "About you"}, {Key: "dates", Title: "Your time"}, {Key: "search", Title: "Look through the courses", Finding: "{fitting_courses} of our courses fit."}}
	c.Questions = []Question{
		{Key: "level", Step: "you", Label: "How much have you worked with wood?", Kind: "choice", Options: []Option{{"beginner", "Not at all, or a little"}, {"some practice", "I have some practice"}, {"experienced", "A lot"}}},
		{Key: "gift", Step: "you", Label: "Is the course a present?", Kind: "yesno"},
		{Key: "free_days", Step: "dates", Label: "How many days do you have?", Kind: "number", Unit: "day", Min: "1", Max: "10"},
		{Key: "weekend_only", Step: "dates", Label: "Only at the weekend?", Kind: "yesno"},
		{Key: "budget", Step: "dates", Label: "What may it cost at most?", Kind: "number", Unit: "EUR", Min: "50", Max: "5000", Optional: true},
	}
	c.Sums = []Sum{
		{Key: "ceiling", Step: "search", Label: "Upper price", Expr: "default(budget, 5000 EUR)", Unit: "EUR"},
		{Key: "fitting_courses", Step: "search", Label: "Fitting courses", Expr: "rows(courses.course, courses.level = level, courses.length <= free_days, courses.price <= ceiling, weekend_only = no or courses.weekend = \"yes\")", Show: true},
		{Key: "cheapest", Step: "search", Label: "Lowest price among them", Expr: "if(fitting_courses > 0, lowest(courses.price, courses.level = level, courses.length <= free_days, courses.price <= ceiling, weekend_only = no or courses.weekend = \"yes\"), 0 EUR)", Unit: "EUR"},
	}
	c.Parts = []Part{
		{Key: "list", Kind: "table", Title: "Courses for you", Table: "courses", Columns: []string{"course", "first_day", "length", "price", "you_make"}, Where: "courses.level = level and courses.length <= free_days and courses.price <= ceiling and (weekend_only = no or courses.weekend = \"yes\")", Sort: "first_day", Limit: 10, Empty: "No course fits all of your answers. Change one of them, or ask us about new dates."},
		{Key: "voucher", Kind: "text", Title: "As a present", When: "gift = yes and fitting_courses > 0", Source: "vouchers", Lines: []Line{{Text: "You can give a voucher from {cheapest}. The person chooses the date later."}}},
		{Key: "bring", Kind: "checklist", Title: "What to bring", When: "fitting_courses > 0", Source: "course_rules", Lines: []Line{{Text: "Closed shoes"}, {Text: "Clothes that may get dusty"}, {Text: "Your own chair for the course “Chair repair”", When: "level = \"some practice\" and free_days >= 3 day"}}},
		{Key: "next_step", Kind: "next", Title: "Your next step", Lines: []Line{{Text: "Places are given in the order of booking. Send us a message to hold one for a week.", Source: "course_rules"}}},
	}
	c.Texts["de"] = map[string]string{
		"Which course fits me?": "Welcher Kurs passt zu mir?", c.Intro: "Fünf kurze Fragen, dann sehen Sie die Holzkurse, die zu Ihnen passen.", c.Job: "Einen Holzkurs finden, der zu Ihrer Erfahrung und Ihrer Zeit passt.",
		"Find a woodworking course": "Einen Holzkurs finden", "About you": "Über Sie", "Your time": "Ihre Zeit", "Look through the courses": "Kurse durchsehen", "{fitting_courses} of our courses fit.": "{fitting_courses} unserer Kurse passen.",
		"How much have you worked with wood?": "Wie viel haben Sie schon mit Holz gearbeitet?", "Not at all, or a little": "Gar nicht oder wenig", "I have some practice": "Ich habe etwas Übung", "A lot": "Viel",
		"Is the course a present?": "Ist der Kurs ein Geschenk?", "How many days do you have?": "Wie viele Tage haben Sie Zeit?", "Only at the weekend?": "Nur am Wochenende?", "What may it cost at most?": "Was darf er höchstens kosten?",
		"Upper price": "Höchster Preis", "Fitting courses": "Passende Kurse", "Lowest price among them": "Niedrigster Preis darunter", "Courses for you": "Kurse für Sie",
		"No course fits all of your answers. Change one of them, or ask us about new dates.": "Kein Kurs passt zu allen Antworten. Ändern Sie eine davon, oder fragen Sie uns nach neuen Terminen.",
		"As a present": "Als Geschenk", "You can give a voucher from {cheapest}. The person chooses the date later.": "Sie können einen Gutschein ab {cheapest} verschenken. Der Termin wird später gewählt.",
		"What to bring": "Was Sie mitbringen", "Closed shoes": "Geschlossene Schuhe", "Clothes that may get dusty": "Kleidung, die staubig werden darf", "Your own chair for the course “Chair repair”": "Ihren eigenen Stuhl für den Kurs „Chair repair“",
		"Your next step": "Ihr nächster Schritt", "Places are given in the order of booking. Send us a message to hold one for a week.": "Plätze werden in der Reihenfolge der Buchung vergeben. Schreiben Sie uns, dann halten wir einen Platz eine Woche frei.",
		"This page only knows our woodworking courses.": "Diese Seite kennt nur unsere Holzkurse.", c.HandPurpose: "Wir verwenden Ihre Angaben nur, um diese Anfrage zu beantworten.",
	}
	c.Examples = []Example{
		{Key: "weekend", Name: "Beginner at the weekend", Goal: "I would like to learn woodworking", Want: "fits", Answers: map[string]string{"level": "beginner", "gift": "yes", "free_days": "2", "weekend_only": "yes", "budget": "200"}, Expect: []string{"fitting_courses = 2", "cheapest = 95 EUR", `shown("voucher")`, `shown("list")`}},
		{Key: "week", Name: "Practised, with time", Goal: "Which course fits me?", Want: "fits", Answers: map[string]string{"level": "some practice", "gift": "no", "free_days": "5", "weekend_only": "no", "budget": ""}, Expect: []string{"fitting_courses = 2", `not shown("voucher")`}},
		{Key: "too_little", Name: "Experienced, one day", Goal: "a weekend class", Want: "fits", Answers: map[string]string{"level": "experienced", "gift": "no", "free_days": "1", "weekend_only": "yes", "budget": ""}, Expect: []string{"fitting_courses = 0", `not shown("bring")`}},
		{Key: "cook", Name: "Somebody who wants to cook", Goal: "Do you offer a cooking course?", Want: "declined"},
	}
	course := Sample{Key: "course", Slug: "which-course", Name: "Which course fits me?", About: "A list from your table that fits experience, time and budget. In English and German.", Snapshot: Snapshot{Def: c,
		Tables: []RawTable{{"courses", "Courses, spring 2027", coursesCSV}},
		Materials: []Material{
			{"vouchers", "Vouchers", "A voucher is valid for two years. The person who gets it chooses the course and the date.", ""},
			{"course_rules", "Course rules", "Please wear closed shoes and clothes that may get dusty. Places are given in the order of booking. We hold a place for a week without payment.", ""},
		}}}

	g := Fresh("What do I need for a garden room?", company)
	g.Look = Look{Accent: "#0b5f73", Paper: "#f4fafb", Ink: "#0d2226", Round: 14}
	g.Intro = "Answer a few questions about the garden room you have in mind. You get the list of papers for the district of Eastmere."
	g.Job = "Find out which papers a garden room in Eastmere needs."
	g.Decline = "This page only covers garden rooms in Eastmere."
	g.Langs = []string{"en", "ar"}
	g.Goals = []Goal{{Key: "papers", Label: "Papers for a garden room", Words: []string{"do I need a permit", "building permit for a garden room", "permission to build a shed", "garden house allowed", "which documents for the building office", "تصريح بناء غرفة حديقة"}}}
	g.Not = []string{"extension of the house", "swimming pool permit", "driving licence", "roof conversion"}
	g.Steps = []Step{{Key: "building", Title: "The building"}, {Key: "place", Title: "The place"}, {Key: "rules", Title: "Compare with the rules"}}
	g.Questions = []Question{
		{Key: "area", Step: "building", Label: "How large is the floor?", Kind: "number", Unit: "m2", Min: "1", Max: "120"},
		{Key: "height", Step: "building", Label: "How high is the highest point?", Kind: "number", Unit: "m", Min: "1.5", Max: "8"},
		{Key: "sleeping", Step: "building", Label: "Will somebody sleep there?", Kind: "yesno"},
		{Key: "border", Step: "place", Label: "How far is it from the neighbour’s border?", Kind: "number", Unit: "m", Min: "0", Max: "200"},
		{Key: "listed", Step: "place", Label: "Is your house a listed building?", Kind: "yesno"},
		{Key: "neighbour", Step: "place", Label: "Does the neighbour agree in writing?", Kind: "yesno", When: "border < 3 m"},
	}
	g.Sums = []Sum{
		{Key: "permit", Step: "rules", Label: "A permit is needed", Expr: "area > 30 m2 or height > 3 m or sleeping = yes or listed = yes", Show: true},
		{Key: "fee", Step: "rules", Label: "Fee of the office", Expr: "tier(fees.fee, fees.area_from, area)", Unit: "EUR", Decimals: 2},
	}
	g.Parts = []Part{
		{Key: "answer_yes", Kind: "text", Title: "You need a permit", When: "permit", Source: "district", Lines: []Line{{Text: "A garden room of {area} with a height of {height} needs a permit before you build."}, {Text: "The fee is {fee}."}}},
		{Key: "answer_no", Kind: "text", Title: "A notice is enough", When: "not permit", Source: "district", Lines: []Line{{Text: "A garden room of {area} with a height of {height} needs no permit. Send a notice two weeks before you start."}}},
		{Key: "papers", Kind: "checklist", Title: "Your papers", Source: "district", Lines: []Line{{Text: "Site plan, scale 1:500, with the distance of {border} to the border"}, {Text: "Drawing with floor and height"}, {Text: "Proof of the fire exit", When: "sleeping = yes"}, {Text: "Consent of the heritage office", When: "listed = yes"}, {Text: "Written consent of the neighbour", When: "neighbour = yes"}, {Text: "Application form, signed", When: "permit"}, {Text: "Notice form, signed", When: "not permit"}}},
		{Key: "careful", Kind: "text", Title: "Please note", When: "border < 3 m and neighbour = no", Source: "district", Lines: []Line{{Text: "Closer than 3 m to the border, the neighbour has to agree in writing. Move the building or ask again."}}},
		{Key: "next_step", Kind: "next", Title: "Your next step", Lines: []Line{{Text: "We draw the plans for you when you order your garden room from us.", Source: "district_help"}}},
	}
	g.Texts["ar"] = map[string]string{
		"What do I need for a garden room?": "ماذا أحتاج لبناء غرفة في الحديقة؟", g.Intro: "أجب عن بعض الأسئلة حول غرفة الحديقة التي تفكر فيها. ستحصل على قائمة الأوراق المطلوبة في منطقة إيستمير.", g.Job: "معرفة الأوراق اللازمة لغرفة حديقة في إيستمير.",
		"Papers for a garden room": "أوراق غرفة الحديقة", "The building": "المبنى", "The place": "المكان", "Compare with the rules": "المقارنة بالقواعد",
		"How large is the floor?": "ما مساحة الأرضية؟", "How high is the highest point?": "كم ارتفاع أعلى نقطة؟", "Will somebody sleep there?": "هل سينام أحد هناك؟", "How far is it from the neighbour’s border?": "كم تبعد عن حدود الجار؟", "Is your house a listed building?": "هل منزلك مبنى تراثي مسجل؟", "Does the neighbour agree in writing?": "هل يوافق الجار كتابيًا؟",
		"A permit is needed": "يلزم تصريح", "Fee of the office": "رسوم المكتب", "You need a permit": "تحتاج إلى تصريح", "A garden room of {area} with a height of {height} needs a permit before you build.": "غرفة حديقة بمساحة {area} وارتفاع {height} تحتاج إلى تصريح قبل البناء.", "The fee is {fee}.": "الرسوم {fee}.",
		"A notice is enough": "يكفي إخطار", "A garden room of {area} with a height of {height} needs no permit. Send a notice two weeks before you start.": "غرفة حديقة بمساحة {area} وارتفاع {height} لا تحتاج إلى تصريح. أرسل إخطارًا قبل أسبوعين من البدء.",
		"Your papers": "أوراقك", "Site plan, scale 1:500, with the distance of {border} to the border": "مخطط الموقع بمقياس 1:500 مع مسافة {border} إلى الحدود", "Drawing with floor and height": "رسم يوضح الأرضية والارتفاع", "Proof of the fire exit": "إثبات وجود مخرج حريق", "Consent of the heritage office": "موافقة مكتب التراث", "Written consent of the neighbour": "موافقة الجار الكتابية", "Application form, signed": "نموذج الطلب موقعًا", "Notice form, signed": "نموذج الإخطار موقعًا",
		"Please note": "يرجى الانتباه", "Closer than 3 m to the border, the neighbour has to agree in writing. Move the building or ask again.": "على بعد أقل من 3 أمتار من الحدود يجب أن يوافق الجار كتابيًا. انقل المبنى أو اسأل مرة أخرى.",
		"Your next step": "خطوتك التالية", "We draw the plans for you when you order your garden room from us.": "نرسم لك المخططات عندما تطلب غرفة الحديقة منا.", "This page only covers garden rooms in Eastmere.": "تختص هذه الصفحة بغرف الحديقة في إيستمير فقط.", g.HandPurpose: "نستخدم بياناتك للرد على هذا الطلب فقط.",
	}
	g.Examples = []Example{
		{Key: "small", Name: "Small shed", Goal: "Do I need a permit for a garden house?", Want: "fits", Answers: map[string]string{"area": "12", "height": "2.4", "sleeping": "no", "border": "4", "listed": "no"}, Expect: []string{"not permit", `shown("answer_no")`, `not shown("answer_yes")`}},
		{Key: "guest_room", Name: "Guest room near the border", Goal: "building permit for a garden room", Want: "fits", Answers: map[string]string{"area": "20", "height": "2.8", "sleeping": "yes", "border": "2.5", "listed": "no", "neighbour": "no"}, Expect: []string{"permit", "fee = 145 EUR", `shown("careful")`}},
		{Key: "limit", Name: "Exactly at the limits", Goal: "Papers for a garden room", Want: "fits", Answers: map[string]string{"area": "30", "height": "3", "sleeping": "no", "border": "3", "listed": "no"}, Expect: []string{"not permit", "not answered(neighbour)"}},
		{Key: "pool", Name: "Swimming pool", Goal: "swimming pool permit", Want: "declined"},
	}
	garden := Sample{Key: "permit", Slug: "garden-room-papers", Name: "What do I need for the permit?", About: "Rules with exact limits lead to a personal list of papers. In English and Arabic.", Snapshot: Snapshot{Def: g,
		Tables: []RawTable{{"fees", "Fees of the building office", feesCSV}},
		Materials: []Material{
			{"district", "Rules of the district of Eastmere, short version", "A garden room needs a permit when its floor is larger than 30 m2, when it is higher than 3 m, when people sleep in it, or when it belongs to a listed building. In all other cases a notice two weeks before the start is enough. Less than 3 m from the border, the neighbour must agree in writing.", ""},
			{"district_help", "What we do for you", "Drawings for the building office are part of every order of a garden room.", ""},
		}}}
	return []Sample{kitchen, course, garden}
}

// Samples returns the ready-made pages in the name of a company.
func Samples(company string) []Sample { return samples(company) }
